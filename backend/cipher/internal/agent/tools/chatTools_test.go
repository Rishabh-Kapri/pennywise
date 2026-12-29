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

// The user reads the answer, so names come as they are. Notes and bank text
// stay out all the same.
func TestChatToolsGiveTheRealNames(t *testing.T) {
	ctx, tools := chatWith(newFake())
	result, err := tools["list_transactions"].Execute(ctx, model.ToolCall{ID: "1", Arguments: json.RawMessage(`{"payees":["Suresh Kumar"]}`)})
	require.NoError(t, err)
	require.Contains(t, result.Content[0].Text, "Suresh Kumar")
	require.Contains(t, result.Content[0].Text, "Gift Suresh")
	require.NotContains(t, result.Content[0].Text, "private note")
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
