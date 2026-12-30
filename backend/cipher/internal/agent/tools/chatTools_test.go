package tools

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func chatWith(f *fake) (context.Context, map[string]Tool) {
	budget := NewBudgetTools(BudgetDeps{Data: f, Sync: f, Accounts: fakeAccounts{}, Groups: fakeBudget{}, Ready: fakeReady{},
		Transactions: f, Sources: fakeSources{}, API: fakeAPI{}, Now: func() time.Time { return today }})
	byName := map[string]Tool{}
	for _, tool := range ChatTools(budget) {
		byName[tool.Definition().Name] = tool
	}
	return utils.WithUserID(utils.WithBudgetID(context.Background(), uuid.New()), uuid.New()), byName
}

// The user reads the answer, so names come as they are. Bank text stays out all
// the same.
func TestChatToolsGiveTheRealNames(t *testing.T) {
	ctx, tools := chatWith(newFake())
	result, err := tools["list_transactions"].Execute(ctx, model.ToolCall{ID: "1", Arguments: json.RawMessage(`{"payees":["Suresh Kumar"]}`)})
	require.NoError(t, err)
	require.Contains(t, result.Content[0].Text, "Suresh Kumar")
	require.Contains(t, result.Content[0].Text, "Gift Suresh")
	require.Contains(t, result.Content[0].Text, `"notes":{"00000000":"private note"}`, "apart, so the privacy filter can take them out")
	require.NotContains(t, result.Content[0].Text, "Some Place")
	require.NotContains(t, result.Content[0].Text, "RAW BANK")

	raw, err := json.Marshal(result)
	require.NoError(t, err)
	shown, err := tools["list_transactions"].Normalize(model.ToolCall{}, raw)
	require.NoError(t, err)
	require.Equal(t, "Found 2 transactions", shown.Summary)
	require.Empty(t, shown.Result)
}

// A line under the label has to add something to it.
func TestChatToolSummaries(t *testing.T) {
	ctx, tools := chatWith(newFake())
	for name, want := range map[string]struct{ args, summary string }{
		"get_transaction": {`{"id":"` + id("00ff01").String() + `"}`, "Suresh Kumar · 2 Apr 2026"},
		"summarize_money": {`{"start_date":"2026-04-01","end_date":"2026-04-10"}`, "1 Apr 2026 – 10 Apr 2026"},
		"get_budget":      {`{"month":"2026-04"}`, "April 2026"},
		"get_goals":       {`{}`, "3 goals"},
		"find":            {`{"query":"e"}`, "Found 12 matches"},
		"list_reviews":    {`{}`, "29 waiting"},
		"get_net_worth":   {`{}`, ""},
		"get_overview":    {`{}`, ""},
	} {
		result, err := tools[name].Execute(ctx, model.ToolCall{ID: "1", Arguments: json.RawMessage(want.args)})
		require.NoError(t, err, name)
		raw, err := json.Marshal(result)
		require.NoError(t, err)
		shown, err := tools[name].Normalize(model.ToolCall{}, raw)
		require.NoError(t, err, name)
		require.Equal(t, want.summary, shown.Summary, name)
		require.Empty(t, shown.Result, name)
	}
}

func TestChatToolsSayHowToPutAMistakeRight(t *testing.T) {
	ctx, tools := chatWith(newFake())
	_, err := tools["summarize_money"].Execute(ctx, model.ToolCall{Arguments: json.RawMessage(`{"categories":["grocer"]}`)})
	require.ErrorContains(t, err, `Did you mean "Groceries"?`)
	for name, tool := range tools {
		_, err := tool.Execute(ctx, model.ToolCall{Arguments: json.RawMessage(`{"notAnArgument":1}`)})
		require.ErrorContains(t, err, "notAnArgument", name)
	}
}

// Providers take one type per field, and an array needs its items.
func TestChatToolSchemas(t *testing.T) {
	var check func(name string, s model.ToolSchema)
	check = func(name string, s model.ToolSchema) {
		require.NotEmpty(t, s.Type, name)
		if s.Type == "array" {
			require.NotNil(t, s.Items, name)
			check(name+"[]", *s.Items)
		}
		for field, property := range s.Properties {
			check(name+"."+field, property)
		}
	}
	_, tools := chatWith(newFake())
	for name, tool := range tools {
		check(name, tool.Definition().InputSchema)
	}
	require.NotNil(t, tools["summarize_money"].Definition().InputSchema.Properties["group_by"].Enum)
}

func answerOf(t *testing.T, name, args string) string {
	t.Helper()
	ctx, tools := chatWith(newFake())
	result, err := tools[name].Execute(ctx, model.ToolCall{Arguments: json.RawMessage(args)})
	require.NoError(t, err)
	return result.Content[0].Text
}

func TestChatAnswersAreSmallAndSayMore(t *testing.T) {
	require.Contains(t, answerOf(t, "summarize_money", `{"group_by":"payee"}`),
		`"rows":{"columns":["name","amount","percent_of_total","transactions","usual_category"],"rows":[["Suresh Kumar",300,75,1,""],["Swiggy",90,22.5,1,"Groceries"]`)
	budget := answerOf(t, "get_budget", `{}`)
	require.Contains(t, budget, `"categories":{"columns":["name","group","assigned","activity","available"],"rows":[["Groceries","🍔 Food",500,-100,400]`)
	require.NotContains(t, budget, "currency")
	require.Contains(t, answerOf(t, "get_goals", `{}`), `"accounts"`)
	require.NotContains(t, answerOf(t, "find", `{"query":"swig"}`), `"id"`, "its name will do")

	_, err := call(t, newFake(), model.AgentPrivacyExact, "get_transaction", `{"id":"00000000"}`)
	require.ErrorContains(t, err, "Several transactions start with 00000000")
	_, err = call(t, newFake(), model.AgentPrivacyExact, "get_transaction", `{"id":"0000000"}`)
	require.ErrorContains(t, err, "id must be")
	_, err = call(t, newFake(), model.AgentPrivacyExact, "get_transaction", `{"id":"ffffffff"}`)
	require.ErrorContains(t, err, "no transaction with that id")
	require.Contains(t, answerOf(t, "get_transaction", `{"id":"00000000-0000-4000-8000-00000000ff01"}`), `"note":"private note"`)
}

func TestNamesInBudget(t *testing.T) {
	f := newFake()
	f.names = append(f.names, model.Named{Kind: model.NamedCategory, ID: id("00cc09"), Name: "Old", ParentID: &food, Hidden: true},
		model.Named{Kind: model.NamedAccount, ID: id("00aa09"), Name: "Closed bank", Type: "savings", Hidden: true})
	budget := NewBudgetTools(BudgetDeps{Data: f})
	names, err := budget.NamesInBudget(utils.WithBudgetID(context.Background(), uuid.New()))
	require.NoError(t, err)
	require.Equal(t, `## Names in this budget
Accounts: Suresh salary (savings account); Nominee card 1234 (credit card); Rose Villa loan (loan)
Categories by group, with what the user puts in them:
- 🍔 Food: Groceries (food and snacks); Gift Suresh
- Rose Villa: Rose Villa
Tags: Goa with Suresh`, names)
}

func TestCompact(t *testing.T) {
	for in, want := range map[string]string{
		`{"b":1,"a":"x & y"}`:                         `{"b":1,"a":"x & y"}`,
		`[{"a":1},{"a":2}]`:                           `[{"a":1},{"a":2}]`,
		`{"l":[{"a":1},{"a":2,"b":true},{"b":1.50}]}`: `{"l":{"columns":["a","b"],"rows":[[1,""],[2,true],["",1.50]]}}`,
		`[{"a":[1,2]},{"a":null},{"a":{"c":1}}]`:      `{"columns":["a"],"rows":[[[1,2]],[null],[{"c":1}]]}`,
		`[1,2,3]`:                                     `[1,2,3]`, `[{"a":1},2,3]`: `[{"a":1},2,3]`, `[]`: `[]`,
	} {
		got, err := compact([]byte(in))
		require.NoError(t, err)
		require.Equal(t, want, string(got))
	}
}
