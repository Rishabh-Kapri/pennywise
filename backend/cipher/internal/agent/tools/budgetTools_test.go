package tools

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// fake is a budget with a person, an address and an account number in its names.
type fake struct {
	names   []model.Named
	filter  *model.TransactionFilter
	queries []model.MoneySummaryQuery
	sync    model.SyncStatus
	err     error
}

func id(end string) uuid.UUID { return uuid.MustParse("00000000-0000-4000-8000-000000" + end) }

var (
	bank, card, loan              = id("00aa01"), id("00aa02"), id("00aa03")
	food, home, system            = id("00bb01"), id("00bb02"), id("00bb03")
	groceries, gift, flat, inflow = id("00cc01"), id("00cc02"), id("00cc03"), id("00cc04")
	shop, person, phone, toCard   = id("00dd01"), id("00dd02"), id("00dd03"), id("00dd04")
	tag                           = id("00ee01")
	secrets                       = []string{"Suresh", "Kumar", "Rose Villa", "9876543210", "Nominee", "Goa", "private note", "RAW BANK", "Some Place", "1234"}
	ptr                           = func(u uuid.UUID) *uuid.UUID { return &u }
	today                         = time.Date(2026, 4, 15, 20, 0, 0, 0, time.UTC) // already the 16th in India
)

func newFake() *fake {
	return &fake{names: []model.Named{
		{Kind: model.NamedAccount, ID: bank, Name: "Suresh salary", Type: "savings", Bank: "hdfc"},
		{Kind: model.NamedAccount, ID: card, Name: "Nominee card 1234", Type: "creditCard"},
		{Kind: model.NamedAccount, ID: loan, Name: "Rose Villa loan", Type: "homeLoan"},
		{Kind: model.NamedGroup, ID: food, Name: "🍔 Food"},
		{Kind: model.NamedGroup, ID: home, Name: "Rose Villa"},
		{Kind: model.NamedGroup, ID: system, Name: "Internal", System: true},
		{Kind: model.NamedCategory, ID: groceries, Name: "Groceries", ParentID: &food, Description: "food\nand snacks"},
		{Kind: model.NamedCategory, ID: gift, Name: "Gift Suresh", ParentID: &food},
		{Kind: model.NamedCategory, ID: flat, Name: "Rose Villa", ParentID: &home},
		{Kind: model.NamedCategory, ID: inflow, Name: "Inflow: Ready to Assign", ParentID: &system, System: true},
		{Kind: model.NamedPayee, ID: shop, Name: "Swiggy"},
		{Kind: model.NamedPayee, ID: person, Name: "Suresh Kumar"},
		{Kind: model.NamedPayee, ID: phone, Name: "9876543210@ybl"},
		{Kind: model.NamedPayee, ID: toCard, Name: "Transfer : Nominee card 1234", ParentID: &card},
		{Kind: model.NamedTag, ID: tag, Name: "Goa with Suresh"},
	}}
}

func (f *fake) Names(context.Context, uuid.UUID) ([]model.Named, error) { return f.names, f.err }

func (f *fake) Summarize(_ context.Context, _ uuid.UUID, q model.MoneySummaryQuery) ([]model.MoneySummaryRow, error) {
	f.queries = append(f.queries, q)
	switch q.GroupBy {
	case "":
		return []model.MoneySummaryRow{{Amount: 400, Count: 4}}, nil
	case model.GroupByMonth:
		return []model.MoneySummaryRow{{Month: q.StartDate[:7], Amount: 400, Count: 4}}, nil
	case model.GroupByPayee:
		return []model.MoneySummaryRow{{ID: ptr(person), Amount: 300, Count: 1}, {ID: ptr(shop), Amount: 90, Count: 1, CategoryID: ptr(groceries)}, {ID: ptr(phone), Amount: 6, Count: 1}, {Amount: 4, Count: 1}}, nil
	case model.GroupByCategoryMonth:
		return []model.MoneySummaryRow{{ID: ptr(gift), Month: "2026-01", Amount: 300, Count: 1}, {ID: ptr(flat), Month: "2026-01", Amount: 40, Count: 1}, {ID: ptr(flat), Month: "2026-03", Amount: 360, Count: 3}}, nil
	case model.GroupByTag:
		return []model.MoneySummaryRow{{ID: ptr(tag), Amount: 400, Count: 4}}, nil
	case model.GroupByAccount:
		return []model.MoneySummaryRow{{ID: ptr(bank), Amount: 400, Count: 4}}, nil
	case model.GroupByCategoryGroup:
		return []model.MoneySummaryRow{{ID: ptr(home), Amount: 400, Count: 4}}, nil
	}
	return []model.MoneySummaryRow{{ID: ptr(gift), Amount: 300, Count: 1}, {ID: ptr(flat), Amount: 100, Count: 3}}, nil
}

func (f *fake) TransactionsByID(_ context.Context, _ uuid.UUID, start string) ([]uuid.UUID, error) {
	var out []uuid.UUID
	for _, known := range []uuid.UUID{id("00ff01"), id("00ff02")} {
		if strings.HasPrefix(known.String(), start) {
			out = append(out, known)
		}
	}
	return out, nil
}

func (f *fake) SyncStatus(context.Context, uuid.UUID, uuid.UUID) (model.SyncStatus, error) {
	return f.sync, nil
}

type fakeAccounts struct{}

func (fakeAccounts) GetAll(context.Context, uuid.UUID) ([]model.Account, error) {
	return []model.Account{
		{ID: bank, Name: "Suresh salary", Type: "savings", Bank: "hdfc", Suffix: "1234", Balance: 1000.126},
		{ID: card, Name: "Nominee card 1234", Type: "creditCard", Balance: -200},
		{ID: loan, Name: "Rose Villa loan", Type: "homeLoan", Balance: 77},
	}, nil
}

type fakeBudget struct{}

func (fakeBudget) GetAll(context.Context, uuid.UUID) ([]model.CategoryGroup, error) {
	on := func(v float64) map[string]float64 { return map[string]float64{"2026-03": v, "2026-04": v} }
	// A balance is stored only for a month something happened in.
	since := func(v float64) map[string]float64 { return map[string]float64{"2026-03": v} }
	return []model.CategoryGroup{
		{ID: food, Name: "🍔 Food", Categories: []model.Category{
			{ID: groceries, Name: "Groceries", Note: "private note", Budgeted: on(500), Activity: on(-100), Balance: since(400)},
			{ID: gift, Name: "Gift Suresh", Budgeted: on(100), Activity: on(-300), Balance: since(-200)},
		}},
		{ID: home, Name: "Rose Villa", Categories: []model.Category{{ID: flat, Name: "Rose Villa", Balance: since(5)}}},
		{ID: system, Name: "Internal", IsSystem: true, Categories: []model.Category{{ID: inflow, Balance: since(-9)}}},
		{Name: "Hidden", Hidden: true, Categories: []model.Category{{ID: id("00cc09"), Name: "Old", Balance: since(-1)}}},
	}, nil
}

type fakeReady struct{}

func (fakeReady) GetInflowBalance(context.Context, uuid.UUID) (float64, error) { return 50, nil }

func (f *fake) GetAllNormalized(_ context.Context, _ uuid.UUID, filter *model.TransactionFilter) (model.PaginatedResponse[model.Transaction], error) {
	f.filter = filter
	text := func(s string) *string { return &s }
	return model.PaginatedResponse[model.Transaction]{Total: 2, Totals: &model.AmountTotals{Outflow: 300}, Data: []model.Transaction{
		{ID: id("00ff01"), Date: "2026-04-02", Amount: -300, PayeeID: ptr(person), PayeeName: text("Suresh Kumar"), AccountID: ptr(bank), AccountName: text("Suresh salary"),
			CategoryID: ptr(gift), CategoryName: text("Gift Suresh"), Note: "private note", RawBankText: text("RAW BANK"), Summary: text("private note"),
			LocationName: text("Some Place"), TagIDs: []uuid.UUID{tag}, Status: model.TransactionStatusUnapproved,
			CategoryParts: model.CategoryParts{{CategoryID: gift, Amount: -200}, {CategoryID: flat, Amount: -100}}},
		{ID: id("00ff02"), Date: "2026-04-01", Amount: -10, PayeeID: ptr(toCard), AccountID: ptr(bank), TransferAccountID: ptr(card)},
	}}, nil
}

func call(t *testing.T, f *fake, p model.AgentPrivacy, name, input string) (string, error) {
	t.Helper()
	ctx := utils.WithUserID(utils.WithBudgetID(context.Background(), uuid.New()), uuid.New())
	tools := NewBudgetTools(BudgetDeps{Data: f, Sync: f, Accounts: fakeAccounts{}, Groups: fakeBudget{}, Ready: fakeReady{}, Transactions: f, Sources: fakeSources{}, API: fakeAPI{}, Now: func() time.Time { return today }})
	answer, err := tools.Call(ctx, Viewer{Privacy: p, AliasKey: []byte("k")}, name, json.RawMessage(input))
	if err != nil {
		return "", err
	}
	out, err := json.Marshal(answer)
	require.NoError(t, err)
	return string(out), nil
}

func TestHiddenNamesNeverLeave(t *testing.T) {
	inputs := map[string][]string{
		"get_overview":      {`{}`},
		"find":              {`{"query":"e"}`, `{"query":"suresh"}`, `{"query":"villa"}`, `{"query":"transfer"}`, `{"query":"payee"}`},
		"list_transactions": {`{}`, `{"payees":["Suresh Kumar"]}`, `{"payees":["Payee 00dd02"]}`, `{"categories":["Rose Villa"]}`, `{"accounts":["Suresh salary"]}`},
		"summarize_money": {`{}`, `{"group_by":"category","compare":true}`, `{"group_by":"category_group"}`, `{"group_by":"payee"}`,
			`{"group_by":"account"}`, `{"group_by":"tag"}`, `{"group_by":"month"}`, `{"group_by":"category_by_month"}`},
		"get_budget":      {`{}`, `{"categories":["Gift Suresh"]}`},
		"get_upcoming":    {`{}`, `{"days":35}`},
		"get_forecast":    {`{}`, `{"count_everyday_spending":true}`},
		"get_transaction": {`{"id":"` + id("00ff01").String() + `"}`},
		"get_loans":       {`{}`, `{"loans":["Loan 00aa03"]}`},
		"get_goals":       {`{}`},
		"get_net_worth":   {`{}`},
		"list_reviews":    {`{}`},
	}
	for _, tool := range NewBudgetTools(BudgetDeps{}).List() {
		require.NotEmpty(t, inputs[tool.Name], "%s needs a case here", tool.Name)
	}
	for _, privacy := range []model.AgentPrivacy{model.AgentPrivacyRedacted, model.AgentPrivacyTotals} {
		for name, cases := range inputs {
			for _, input := range cases {
				out, err := call(t, newFake(), privacy, name, input)
				if err != nil {
					// An error may repeat only what the agent wrote itself.
					var mistake *InputError
					require.ErrorAs(t, err, &mistake, "%s %s", name, input)
					out = err.Error()
				}
				out = strings.ReplaceAll(strings.ToLower(out), "goal", "") // not Goa
				for _, secret := range secrets {
					if !strings.Contains(input, secret) {
						require.NotContains(t, strings.ToLower(out), strings.ToLower(secret), "%s %s %s", privacy, name, input)
					}
				}
			}
		}
	}
}

func TestExactStillMasksNumbersAndNotes(t *testing.T) {
	out, err := call(t, newFake(), model.AgentPrivacyExact, "list_transactions", `{}`)
	require.NoError(t, err)
	require.Contains(t, out, "Suresh Kumar")
	require.Contains(t, out, `"split":[{"category":"Gift Suresh","amount":-200}`)
	for _, never := range []string{"private note", "RAW BANK", "Some Place"} {
		require.NotContains(t, out, never)
	}
	out, err = call(t, newFake(), model.AgentPrivacyExact, "summarize_money", `{"group_by":"payee"}`)
	require.NoError(t, err)
	require.NotContains(t, out, "9876543210")
}

func TestTotalsOnlyShowsNoSinglePayment(t *testing.T) {
	refused := map[string]string{
		"list_transactions": `{}`,
		"summarize_money":   `{"group_by":"payee"}`,
		"get_transaction":   `{"id":"` + id("00ff01").String() + `"}`,
	}
	for name, input := range refused {
		_, err := call(t, newFake(), model.AgentPrivacyTotals, name, input)
		require.ErrorContains(t, err, "Connected agents", name)
	}
	for _, input := range []string{`{"payees":["Swiggy"]}`, `{"tags":["Goa with Suresh"]}`, `{"accounts":["Suresh salary"]}`,
		`{"start_date":"2026-04-03","end_date":"2026-04-16"}`, `{"start_date":"2026-03-01","end_date":"2026-03-10"}`} {
		_, err := call(t, newFake(), model.AgentPrivacyTotals, "summarize_money", input)
		require.ErrorContains(t, err, "totals only", input)
	}
	out, err := call(t, newFake(), model.AgentPrivacyTotals, "summarize_money", `{"group_by":"category"}`)
	require.NoError(t, err)
	require.NotContains(t, out, `"transactions"`, "a count of one says the total is a single payment")
	out, err = call(t, newFake(), model.AgentPrivacyTotals, "get_overview", `{}`)
	require.NoError(t, err)
	require.NotContains(t, out, `"accounts"`)
	require.Contains(t, out, `"bank_accounts":1000.13`)
}

func TestFindHiddenNames(t *testing.T) {
	for query, found := range map[string]bool{"suresh": true, "Suresh Kumar": true, "sur": false, "s": false, "villa": true, "9876543210": false} {
		out, err := call(t, newFake(), model.AgentPrivacyRedacted, "find", `{"query":"`+query+`"}`)
		require.NoError(t, err)
		require.Equal(t, found, strings.Contains(out, "00dd02") || strings.Contains(out, "00cc03"), query)
	}
	out, err := call(t, newFake(), model.AgentPrivacyRedacted, "find", `{"query":"swig"}`)
	require.NoError(t, err)
	require.Contains(t, out, `"name":"Swiggy"`)
}

func TestFilters(t *testing.T) {
	f := newFake()
	_, err := call(t, f, model.AgentPrivacyRedacted, "list_transactions",
		`{"payees":["Payee 00dd02"],"categories":["🍔 Food"],"direction":"out","min_amount":100,"include_transfers":false,"sort":"largest","start_date":"2026-01-01"}`)
	require.NoError(t, err)
	require.Equal(t, []uuid.UUID{person}, f.filter.PayeeIDs)
	require.Equal(t, []uuid.UUID{groceries, gift}, f.filter.CategoryIDs, "a group stands for its categories")
	require.False(t, *f.filter.MoneyIn)
	require.True(t, f.filter.NoTransfers && f.filter.LargestFirst)
	require.Equal(t, "2026-01-01", *f.filter.StartDate)

	for name, inputs := range map[string][]string{
		"list_transactions": {`{"payees":["Nobody"]}`, `{"limit":500}`, `{"direction":"sideways"}`, `{"sort":"best"}`, `{"start_date":"April"}`, `{"cursor":"x"}`,
			`{"unknown":1}`, `{"search":"doctor"}`, `{"start_date":"2026-02-01","end_date":"2026-01-01"}`, `[]`, `{} {}`},
		"summarize_money": {`{"group_by":"shop"}`, `{"show":"income","group_by":"category"}`, `{"show":"income","group_by":"category_by_month"}`, `{"group_by":"category_by_month","start_date":"2024-01-01"}`, `{"limit":-1}`},
		"get_budget":      {`{"month":"April"}`},
		"get_upcoming":    {`{"days":36}`, `{"days":-1}`},
		"get_forecast":    {`{"days":45}`},
		"get_transaction": {`{}`, `{"id":"x"}`, `{"id":"` + uuid.NewString() + `"}`},
		"get_loans":       {`{"loans":["Suresh salary"]}`},
		"get_net_worth":   {`{"start_month":"April"}`, `{"end_month":"2026-05"}`, `{"start_month":"2026-04","end_month":"2026-01"}`, `{"start_month":"2010-01"}`},
	} {
		for _, input := range inputs {
			_, err := call(t, newFake(), model.AgentPrivacyExact, name, input)
			var mistake *InputError
			require.ErrorAs(t, err, &mistake, "%s %s", name, input)
		}
	}
	f = newFake()
	f.names = append(f.names, model.Named{Kind: model.NamedPayee, ID: id("00dd09"), Name: "swiggy"})
	_, err = call(t, f, model.AgentPrivacyExact, "list_transactions", `{"payees":["Swiggy"]}`)
	require.ErrorContains(t, err, "00dd09", "two of a name: say which ids")
}

func TestSummarize(t *testing.T) {
	f := newFake()
	out, err := call(t, f, model.AgentPrivacyExact, "summarize_money", `{"group_by":"payee","limit":1}`)
	require.NoError(t, err)
	require.JSONEq(t, `{"as_of":"2026-04-16","currency":"INR","result":{"show":"spending","period":{"start_date":"2026-04-01","end_date":"2026-04-16"},
		"total":400,"transactions":4,"rows":[{"name":"Suresh Kumar","amount":300,"percent_of_total":75,"transactions":1}],
		"other":{"name":"Other","amount":100,"percent_of_total":25,"transactions":3}}}`, out)
	out, err = call(t, newFake(), model.AgentPrivacyExact, "summarize_money", `{"group_by":"month","start_date":"2026-01-01","end_date":"2026-03-31"}`)
	require.NoError(t, err)
	require.Contains(t, out, `"average_per_month":133.33`)
	require.Contains(t, out, `{"name":"2026-02","amount":0,"percent_of_total":0,"transactions":0}`, "an empty month still shows")
}

func TestPreviousPeriod(t *testing.T) {
	for _, tc := range [][4]string{
		{"2026-04-01", "2026-04-16", "2026-03-01", "2026-03-16"}, // so far, against the same days
		{"2026-03-01", "2026-03-30", "2026-02-01", "2026-02-28"}, // a shorter month before
		{"2026-03-01", "2026-03-31", "2026-02-01", "2026-02-28"},
		{"2026-02-01", "2026-02-28", "2026-01-01", "2026-01-31"},
		{"2025-01-01", "2025-12-31", "2024-01-01", "2024-12-31"},
		{"2026-01-01", "2026-04-16", "2025-09-01", "2025-12-16"},
		{"2026-04-10", "2026-04-16", "2026-04-03", "2026-04-09"},
	} {
		require.Equal(t, period{tc[2], tc[3]}, period{tc[0], tc[1]}.previous(), "%v", tc)
	}
}

func TestOverviewAndBudget(t *testing.T) {
	f := newFake()
	since := time.Date(2026, 4, 12, 0, 0, 0, 0, time.UTC)
	f.sync = model.SyncStatus{IncompleteSince: &since}
	out, err := call(t, f, model.AgentPrivacyExact, "get_overview", `{}`)
	require.NoError(t, err)
	require.Contains(t, out, "12 April 2026", "stale data comes with a warning")
	require.Contains(t, out, `"overspent_categories":[{"name":"Gift Suresh","available":-200}]`, "not the system or hidden group")
	require.Contains(t, out, `{"name":"Rose Villa loan","type":"loan"}`, "a loan's entries aren't what is owed")

	out, err = call(t, newFake(), model.AgentPrivacyExact, "get_budget", `{"categories":["food"]}`)
	require.NoError(t, err)
	require.Contains(t, out, `"name":"🍔 Food","assigned":600`, "found without its emoji")
	require.NotContains(t, out, "Rose Villa")
	out, err = call(t, newFake(), model.AgentPrivacyExact, "get_budget", `{"month":"2026-03"}`)
	require.NoError(t, err)
	require.Contains(t, out, `"month":"2026-03","ready_to_assign_now":50,"assigned":600,"activity":-400,"available":205`)
}

func TestOtherErrorsAreNotShown(t *testing.T) {
	f := newFake()
	f.err = errors.New("db down")
	_, err := call(t, f, model.AgentPrivacyExact, "get_overview", `{}`)
	var mistake *InputError
	require.False(t, errors.As(err, &mistake))
	_, err = call(t, newFake(), "", "get_overview", `{}`)
	require.Error(t, err, "no privacy setting means no answer")
}

func TestCategoryByMonth(t *testing.T) {
	out, err := call(t, newFake(), model.AgentPrivacyExact, "summarize_money", `{"group_by":"category_by_month","start_date":"2026-01-01","end_date":"2026-03-31"}`)
	require.NoError(t, err)
	require.Contains(t, out, `"months":["2026-01","2026-02","2026-03"],"rows":[{"name":"Rose Villa","amount":400,"transactions":4,"by_month":[40,0,360],"average_per_month":133.33}`)
	out, err = call(t, newFake(), model.AgentPrivacyExact, "summarize_money", `{"group_by":"category_by_month","limit":1,"start_date":"2026-01-01","end_date":"2026-03-31"}`)
	require.NoError(t, err)
	require.Contains(t, out, `"other":{"name":"Other","amount":300,"transactions":1,"by_month":[300,0,0]}`)
}

// Connected agents aren't offered what only the user's own chat may use.
func TestOwnerFieldsStayInTheChat(t *testing.T) {
	budget := NewBudgetTools(BudgetDeps{})
	for _, tool := range budget.List() {
		require.NotContains(t, tool.Input.Properties, "search", tool.Name)
		require.NotContains(t, tool.Input.PropertyOrder, "search", tool.Name)
	}
	for _, tool := range ChatTools(budget) {
		if tool.Definition().Name == "list_transactions" {
			require.Contains(t, tool.Definition().InputSchema.Properties, "search")
		}
	}
}
