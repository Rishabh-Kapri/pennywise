package privacy

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

func TestIdentifiers(t *testing.T) {
	for _, test := range []struct{ name, in, want string }{
		{"bank alert keeps what reading needs",
			"Dear Customer, Rs.12,500.00 has been debited from account 4567 to VPA 9876543210@ybl JOHN DOE on 14-07-25. Your UPI transaction reference number is 512345678901.",
			"Dear Customer, Rs.12,500.00 has been debited from account 4567 to VPA upi1@ybl JOHN DOE on 14-07-25. Your UPI transaction reference number is 512345678901."},
		{"account", "Account No : 50100123456789", "Account No : [account 1 ending 6789]"},
		{"card in groups", "Card 4321 1234 5678 9012 used", "Card [card 1 ending 9012] used"},
		{"bare card", "paid with 4321123456789012", "paid with [number 1 ending 9012]"},
		{"already masked", "card XX1234 and **4567", "card XX1234 and **4567"},
		{"same value same alias", "A/c 123456789 and a/c 123456789, a/c 987654321",
			"A/c [account 1 ending 6789] and a/c [account 1 ending 6789], a/c [account 2 ending 4321]"},
		{"phones", "call +91 98765 43210 or 9876543211", "call [phone 2] or [phone 1]"},
		{"email keeps its domain", "from asha.rao@example.com", "from person1@example.com"},
		{"shop's payment address", "to swiggystores@icici", "to swiggystores@icici"},
		{"PAN", "PAN ABCPE1234F", "PAN [PAN 1]"},
		{"credentials", "key sk-abcdefghijklmnop1234 Bearer abcdef0123456789 otp is 482913",
			"key [secret removed] [secret removed] otp is [secret removed]"},
		{"ids and dates", "budget 0b0e8a34-1234-4123-8123-123456789012 on 2026-12-22", "budget 0b0e8a34-1234-4123-8123-123456789012 on 2026-12-22"},
		{"amounts", "₹1,23,456,789.50 and 1234567890.25", "₹1,23,456,789.50 and 1234567890.25"},
	} {
		t.Run(test.name, func(t *testing.T) {
			a := newAliases()
			got := a.identifiers(test.in)
			if got != test.want {
				t.Fatalf("got  %s\nwant %s", got, test.want)
			}
			if again := a.identifiers(got); again != got {
				t.Fatalf("masking twice changed it: %s", again)
			}
			if !strings.Contains(test.want, "secret removed") && a.restore(got) != test.in {
				t.Fatalf("restored to %s", a.restore(got))
			}
		})
	}
}

func TestAmounts(t *testing.T) {
	for in, want := range map[string]string{
		"spent ₹4,500 at Swiggy":            "spent [amount hidden] at Swiggy",
		"Rs. 99.50, 45 rupees and 2 lakh":   "[amount hidden], [amount hidden] and [amount hidden]",
		"about 1200 in 2026-11 or Dec 2026": "about [amount hidden] in 2026-11 or Dec 2026",
		"12.5% off, 3 payments, 10:45":      "12.5% off, 3 payments, 10:45",
		"card ending 1234, XX4567":          "card ending 1234, XX4567",
		"[account 1 ending 6789]":           "[account 1 ending 6789]",
		"Amount: -450.00":                   "Amount: -[amount hidden]",
	} {
		if got := amounts(in); got != want {
			t.Errorf("%s\ngot  %s\nwant %s", in, got, want)
		}
	}
}

func text(s string) []model.ContentBlock { return []model.ContentBlock{{Type: "text", Text: s}} }

// conversation has a real amount, note, account number and row at every place
// one can reach a model from.
func conversation() model.ChatRequest {
	call := func(id, name, args string) model.AgentMessage {
		return model.AgentMessage{Role: model.RoleAssistant, ToolCalls: []model.ToolCall{{ID: id, Name: name, Arguments: json.RawMessage(args)}}}
	}
	result := func(id, name, body string) model.AgentMessage {
		return model.AgentMessage{Role: model.RoleTool, ToolResult: &model.ToolResult{ToolCallId: id, Name: name, Content: text(body)}}
	}
	return model.ChatRequest{
		Tools: []model.ToolDefiniton{{Name: "summarize_money"}, {Name: "list_transactions"}, {Name: "execute_sql"}},
		Messages: []model.AgentMessage{
			{Role: model.RoleSystem, Content: []model.ContentBlock{{Text: "fixed ₹3,320", Cacheable: true}, {Text: "memory: salary 81111 into account 50100123456789"}}},
			{Role: model.RoleUser, Content: text("did I spend 72222 from a/c 50100123456789?")},
			{Role: model.RoleAssistant, Content: text("Yes, ₹63,333 at Asha Clinic")},
			call("1", "list_transactions", `{"limit":5}`),
			result("1", "list_transactions", `{"transactions":[{"amount":-54444,"payeeName":"Asha Clinic","note":"secret scan"}]}`),
			call("2", "summarize_money", `{"group_by":"payee"}`),
			result("2", "summarize_money", `{"total":-45555,"rows":[{"name":"Asha Clinic","amount":-45,"transactions":120}],"note":"Showing the top groups"}`),
			call("3", "execute_sql", `{"query":"SELECT t.note AS n FROM transactions t"}`),
			result("3", "execute_sql", `[{"n":"secret loan"}]`),
			call("4", "execute_sql", `{"query":"SELECT t.amount FROM transactions t WHERE t.budget_id = 'x'"}`),
			result("4", "execute_sql", `[{"amount":-36666}]`),
		},
	}
}

func rules(mode model.LLMPrivacyMode, notes bool) model.LLMPrivacy {
	return model.LLMPrivacy{model.LLMPrivacyAssistant: {Mode: mode, Notes: notes}}
}

func TestRequest(t *testing.T) {
	for _, test := range []struct {
		name          string
		rules         model.LLMPrivacy
		present, gone []string
		tools         int
	}{
		{"default", nil,
			[]string{"81111", "72222", "63,333", "54444", "45555", "36666", "Asha Clinic", "Showing the top"}, []string{"50100123456789", "secret"}, 3},
		{"notes allowed", rules(model.LLMPrivacyExact, true), []string{"secret scan", "secret loan"}, []string{"50100123456789"}, 3},
		{"totals only", rules(model.LLMPrivacyAggregates, false),
			[]string{"72222", "45555"}, []string{"50100123456789", "81111", "63,333", "54444", "36666", "secret"}, 1},
		{"no amounts", rules(model.LLMPrivacyNoAmounts, false),
			[]string{"Asha Clinic", "120"}, []string{"50100123456789", "81111", "72222", "63,333", "54444", "45555", "-45", "36666", "secret"}, 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			original := conversation()
			before, _ := json.Marshal(original)
			req, err := NewSession(test.rules, model.LLMPurposeAgentTurn).Request(original)
			if err != nil {
				t.Fatal(err)
			}
			sent, _ := json.Marshal(req.Messages)
			for _, want := range test.present {
				if !strings.Contains(string(sent), want) {
					t.Errorf("%q wasn't sent", want)
				}
			}
			for _, leak := range test.gone {
				if strings.Contains(string(sent), leak) {
					t.Errorf("%q was sent: %s", leak, sent)
				}
			}
			if len(req.Tools) != test.tools {
				t.Errorf("tools = %v", req.Tools)
			}
			if req.Messages[0].Content[0].Text != "fixed ₹3,320" {
				t.Error("the cached prompt changed")
			}
			if after, _ := json.Marshal(original); string(after) != string(before) {
				t.Error("the caller's conversation changed")
			}
		})
	}
}

func TestMemoryNeverSeesHeldBackAmounts(t *testing.T) {
	transcript := `1. [2026-12-22 10:00] Tool: {"amount":-54444,"note":"secret scan"} User: 72222?`
	req := model.ChatRequest{Messages: []model.AgentMessage{{Role: model.RoleUser, Content: text(transcript)}}}
	got, err := NewSession(rules(model.LLMPrivacyAggregates, false), model.LLMPurposeMemoryObserve).Request(req)
	if err != nil {
		t.Fatal(err)
	}
	sent := got.Messages[0].Content[0].Text
	for _, leak := range []string{"54444", "72222", "secret"} {
		if strings.Contains(sent, leak) {
			t.Errorf("%q was sent: %s", leak, sent)
		}
	}
	if !strings.Contains(sent, "2026-12-22 10:00") {
		t.Errorf("lost the time: %s", sent)
	}
}

func TestOffBlocksOnlyItsTask(t *testing.T) {
	off := model.LLMPrivacy{model.LLMPrivacyStatements: {Mode: model.LLMPrivacyOff}}
	if _, err := NewSession(off, model.LLMPurposeStatementFallback).Request(model.ChatRequest{}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("err = %v", err)
	}
	if _, err := NewSession(off, model.LLMPurposePipelineExtract).Request(model.ChatRequest{}); err != nil {
		t.Fatal(err)
	}
	if err := NewSession(rules(model.LLMPrivacyOff, false), model.LLMPurposeModelTest).Allowed(); err != nil {
		t.Fatalf("a model test is blocked: %v", err)
	}
}

func TestReadsNotes(t *testing.T) {
	for query, want := range map[string]bool{
		"SELECT t.amount, p.name FROM transactions t JOIN payees p ON p.id = t.payee_id":                                        false,
		"SELECT sum(amount) FROM transactions WHERE amount < 0":                                                                 false,
		"SELECT name FROM payees WHERE name ILIKE '%notebook%'":                                                                 false,
		"SELECT count(*) AS transactions, c.name FROM transactions t JOIN categories c ON c.id = t.category_id GROUP BY c.name": false,
		"SELECT NOTE FROM transactions":                                                                                         true,
		"SELECT t::text FROM transactions t":                                                                                    true,
		"SELECT to_jsonb(t) FROM transactions AS t":                                                                             true,
		"SELECT t FROM transactions t":                                                                                          true,
		"SELECT l FROM transaction_lines l":                                                                                     true,
		"SELECT row_to_json(transaction_lines) FROM transaction_lines":                                                          true,
		"SELECT c.name, sum(l.amount) FROM transaction_lines l JOIN categories c ON c.id = l.category_id GROUP BY c.name":       false,
		"SELECT row_to_json(transactions) FROM transactions":                                                                    true,
	} {
		args, _ := json.Marshal(map[string]string{"query": query})
		if got := readsNotes(args); got != want {
			t.Errorf("%s = %v", query, got)
		}
	}
}

func TestStreamRestoresSplitAliases(t *testing.T) {
	session := NewSession(nil, model.LLMPurposeAgentTurn)
	masked := session.Text("account 50100123456789 and 9876543210@ybl")
	if strings.Contains(masked, "50100123456789") || strings.Contains(masked, "9876543210") {
		t.Fatal(masked)
	}
	for size := 1; size <= len(masked); size++ {
		in := make(chan model.StreamChunk)
		go func() {
			defer close(in)
			for at := 0; at < len(masked); at += size {
				in <- model.StreamChunk{Type: model.ChunkEventText, Text: masked[at:min(at+size, len(masked))]}
			}
			for at := 0; at < len(masked); at += size {
				in <- model.StreamChunk{Type: model.ChunkEventToolCallDelta, OutputIndex: 1, ToolArgsDelta: masked[at:min(at+size, len(masked))]}
			}
			// An answer that ends in what looks like the start of an alias.
			in <- model.StreamChunk{Type: model.ChunkEventText, Text: "[acc"}
			in <- model.StreamChunk{Type: model.ChunkEventCompleted}
		}()
		var text, args string
		var last model.ChunkEvent
		for chunk := range session.Stream(context.Background(), in) {
			text += chunk.Text
			args += chunk.ToolArgsDelta
			last = chunk.Type
		}
		want := "account 50100123456789 and 9876543210@ybl"
		if text != want+"[acc" || args != want || last != model.ChunkEventCompleted {
			t.Fatalf("size %d: text %q args %q last %s", size, text, args, last)
		}
	}
}

func TestDecisionRoundTrip(t *testing.T) {
	session := NewSession(nil, model.LLMPurposePipelineVerify)
	found := "Found in the message."
	req, err := session.Decision(model.DecisionRequest{
		State:     model.State{Query: "Rs.500 to 9876543210@ybl"},
		Questions: map[string]model.Intent{"vpa": {Criteria: map[string]*string{"9876543210@ybl": &found, "none": &found}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := req.Questions["vpa"].Criteria["upi1@ybl"]; !ok || req.State.Query != "Rs.500 to upi1@ybl" {
		t.Fatalf("sent %+v", req)
	}
	choice := "upi1@ybl"
	res := session.DecisionAnswer(&model.DecisionResponse{Answers: map[string]model.Answer{
		"vpa": {Choice: &choice, Probabilities: map[string]float64{"upi1@ybl": 0.9}},
	}})
	if *res.Answers["vpa"].Choice != "9876543210@ybl" || res.Answers["vpa"].Probabilities["9876543210@ybl"] != 0.9 {
		t.Fatalf("got %+v", res.Answers["vpa"])
	}
}

// What the query hides, the choices hide too.
func TestDecisionChoicesAreMaskedLikeTheQuery(t *testing.T) {
	session := NewSession(nil, model.LLMPurposePipelineVerify)
	found, none := "Found in the message.", "None of these."
	question := func(choices ...string) model.Intent {
		criteria := map[string]*string{"none": &none}
		for _, choice := range choices {
			criteria[choice] = &found
		}
		return model.Intent{Criteria: criteria}
	}
	req, err := session.Decision(model.DecisionRequest{
		State: model.State{Query: "Rs.500 debited from account 123456789012, card 4321 8765 2109 6543, A/c XX998877665. UPI ref no 512345678901. " +
			"OTP482913 is your OTP, or use 7391 as the code. Order 482913. Call 9876543210 or pay 9876543210@ybl."},
		Questions: map[string]model.Intent{
			"ref":     question("123456789012", "XX998877665", "512345678901", "OTP482913", "482913"),
			"account": question("4321", "8765", "2109", "6543", "7391"),
			"code":    question("7391"),
			"vpa":     question("9876543210@ybl"),
			"channel": question("UPI", "CARD"),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{
		"ref":     {"512345678901", "XX[account 2 ending 7665]", "[account 1 ending 9012]", "none"},
		"account": {"6543", "none"}, // the card's ending, which its alias shows
		"vpa":     {"none", "upi1@ybl"},
		"channel": {"CARD", "UPI", "none"},
	}
	for name, choices := range want {
		if got := slices.Sorted(maps.Keys(req.Questions[name].Criteria)); !slices.Equal(got, choices) {
			t.Errorf("%s: offered %q, want %q (query %q)", name, got, choices, req.State.Query)
		}
	}
	if _, ok := req.Questions["code"]; ok {
		t.Error("asked a question with only none left to pick")
	}
	for alias, real := range map[string]string{"[account 1 ending 9012]": "123456789012", "XX[account 2 ending 7665]": "XX998877665", "6543": "6543"} {
		res := session.DecisionAnswer(&model.DecisionResponse{Answers: map[string]model.Answer{"ref": {Choice: &alias}}})
		if got := *res.Answers["ref"].Choice; got != real {
			t.Errorf("%s came back as %s, want %s", alias, got, real)
		}
	}
}

func TestStableMask(t *testing.T) {
	key := []byte("owner")
	a, b := StableMask(key, "debit 9876543210@ybl"), StableMask(key, "debit 9876543211@ybl")
	if a == b || a != StableMask(key, "debit 9876543210@ybl") || strings.Contains(a, "98765") {
		t.Fatal(a, b)
	}
	if got := StableMask(key, "debit Swiggy"); got != "debit Swiggy" {
		t.Fatal(got)
	}
}

func TestCodesAndPasswords(t *testing.T) {
	const gone = "[secret removed]"
	for text, want := range map[string]string{
		"482913 is your OTP for login":                                  gone + " is your OTP for login",
		"OTP 482913 for Rs 5000 at Amazon":                              "OTP " + gone + " for Rs 5000 at Amazon",
		"OTP for INR 5000 on card ending 6789 is 482913, valid 10 mins": "OTP for INR 5000 on card ending 6789 is " + gone + ", valid 10 mins",
		"Your verification code: 482-913":                               "Your verification code: " + gone,
		// Lines of an email joined together.
		"Enter this code to continue to Expo:482913This code expires in 10 minutes": "Enter this code to continue to Expo:" + gone + "This code expires in 10 minutes",
		"Your OTP482913Do not share":                  "Your OTP" + gone + "Do not share",
		"PAN ABCPE1234FDate":                          "PAN [PAN 1]Date",
		"Call 98765 43210Thanks":                      "Call [phone 1]Thanks",
		"Card 4111 1111 1111 1111Valid":               "Card [card 1 ending 1111]Valid",
		"CVV 123":                                     "CVV " + gone,
		"password: hunter":                            "password: " + gone,
		"Your password is required":                   "Your password is required",
		"Paid Rs. 1,200.50 without OTP on 2026-03-04": "Paid Rs. 1,200.50 without OTP on 2026-03-04",
		"Order 482913 shipped, pay 5000":              "Order 482913 shipped, pay 5000",
		// A warning about codes doesn't make the alert's own numbers codes.
		"Rs.500 spent on A/c 1234 at Zepto. Do not share OTP or CVV with anyone": "Rs.500 spent on A/c 1234 at Zepto. Do not share OTP or CVV with anyone",
		"Avl bal 5000. Never share OTP":                                          "Avl bal 5000. Never share OTP",
		"Avl bal 5000 Never share OTP":                                           "Avl bal 5000 Never share OTP",
		"Your OTP was verified. Amount 4500 debited from account 4321":           "Your OTP was verified. Amount 4500 debited from account 4321",
		"Paid 750 from card no. 4321\nNever share your CVV":                      "Paid 750 from card no. 4321\nNever share your CVV",
		"Your balance is 5000. Never share OTP":                                  "Your balance is 5000. Never share OTP",
		// But a real code stays masked, whatever is around it.
		"OTP for Rs. 500 to be paid is 482913":                                  "OTP for Rs. 500 to be paid is " + gone,
		"Your OTP for Rs. 4500 to be debited is 482913":                         "Your OTP for Rs. 4500 to be debited is " + gone,
		"OTP for Rs. 500 due is 482913":                                         "OTP for Rs. 500 due is " + gone,
		"OTP for Rs. 4500.25 to be debited is 482913":                           "OTP for Rs. 4500.25 to be debited is " + gone,
		"OTP for card 482913":                                                   "OTP for card " + gone,
		"Use this OTP to verify your account 4829":                              "Use this OTP to verify your account " + gone,
		"Here is your OTP.482913Never share it":                                 "Here is your OTP." + gone + "Never share it",
		"Your OTP is below. To verify your account: 482913":                     "Your OTP is below. To verify your account: " + gone,
		"Your OTP is below. To verify your account 482913":                      "Your OTP is below. To verify your account " + gone,
		"Your OTP is below. To verify your account 4829":                        "Your OTP is below. To verify your account " + gone,
		"For login to your account 4829 is the OTP":                             "For login to your account " + gone + " is the OTP",
		"482913. Use this OTP to pay":                                           gone + ". Use this OTP to pay",
		"Your OTP for payment of Rs 4500 on card ending 4321 is 482913. Thanks": "Your OTP for payment of Rs 4500 on card ending 4321 is " + gone + ". Thanks",
		"Amount 4500 debited. Your code for the next one, an OTP, is 7391":      "Amount 4500 debited. Your code for the next one, an OTP, is " + gone,
	} {
		if got := newAliases().identifiers(text); got != want {
			t.Errorf("%q\n got %q\nwant %q", text, got, want)
		}
	}
}

func TestPurchasesOnlyForModelsThatMaySeeReceipts(t *testing.T) {
	local := model.UserLLMModel{Provider: model.LLMProviderOllama, Slug: "qwen", BaseURL: "http://10.0.0.2:11434"}
	cloud := model.UserLLMModel{Provider: "openrouter", Slug: "x"}
	allowed := cloud
	allowed.Privacy = model.LLMPrivacy{model.LLMPrivacyReceipts: {Mode: model.LLMPrivacyExact}}
	for name, test := range map[string]struct {
		model model.UserLLMModel
		sees  bool
	}{"own server": {local, true}, "cloud": {cloud, false}, "cloud, allowed": {allowed, true}} {
		s := ForModel(context.Background(), test.model, model.LLMPurposeAgentTurn)
		out := s.ToolResult(model.ToolCall{Name: PurchasesTool}, model.ToolResult{Content: []model.ContentBlock{{Type: "text", Text: `{"bought":"treadmill"}`}}})
		if sees := strings.Contains(out.Content[0].Text, "treadmill"); sees != test.sees || s.Purchases() != test.sees {
			t.Errorf("%s sees %v: %s", name, sees, out.Content[0].Text)
		}
	}
}

// A chat's answers can hold notes from when it was on the owner's own model.
func TestNotesApartFromTheirRows(t *testing.T) {
	result := model.ToolResult{Name: "list_transactions", Content: text(`{"as_of":"x","result":{"transactions":{"columns":["id"],"rows":[["ab12cd34"]]},"notes":{"ab12cd34":"secret scan"}}}`)}
	for _, notes := range []bool{true, false} {
		got := NewSession(rules(model.LLMPrivacyExact, notes), model.LLMPurposeAgentTurn).ToolResult(model.ToolCall{}, result).Content[0].Text
		if strings.Contains(got, "secret") != notes || !strings.Contains(got, "ab12cd34") {
			t.Errorf("notes %v: %s", notes, got)
		}
	}
	req, err := NewSession(rules(model.LLMPrivacyNoAmounts, false), model.LLMPurposeAgentTurn).Request(model.ChatRequest{
		Messages: []model.AgentMessage{{Role: model.RoleAssistant, Reasoning: "They spent ₹81,111 from 50100123456789."}}})
	if err != nil || strings.Contains(req.Messages[0].Reasoning, "81,111") || strings.Contains(req.Messages[0].Reasoning, "50100123456789") {
		t.Errorf("reasoning %q, %v", req.Messages[0].Reasoning, err)
	}
}
