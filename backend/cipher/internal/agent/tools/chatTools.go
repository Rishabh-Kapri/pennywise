package tools

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"strconv"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/jsonschema-go/jsonschema"
)

// chatTool gives the chat one of the BudgetTools, so Penny and connected agents
// give the same figures. The names it returns are the real ones: the model's
// privacy.Session filters them on the way out, and puts them back in the answer.
type chatTool struct {
	toolLabels
	tools *BudgetTools
	tool  BudgetTool
}

// chatLabels are what the chat shows for each tool. A tool without them would
// run unseen, so ChatTools needs one for every tool.
var chatLabels = map[string]toolLabels{
	"get_overview":      {"Looking at your budget...", "Looked at your budget"},
	"find":              {"Looking up names...", "Looked up names"},
	"list_transactions": {"Finding transactions...", "Found transactions"},
	"summarize_money":   {"Adding up money...", "Added up money"},
	"get_budget":        {"Reading your budget...", "Read your budget"},
	"get_upcoming":      {"Checking what's due...", "Checked what's due"},
	"get_forecast":      {"Looking ahead...", "Looked ahead"},
	"get_transaction":   {"Opening the payment...", "Opened the payment"},
	"get_loans":         {"Checking your loans...", "Checked your loans"},
	"get_goals":         {"Checking your goals...", "Checked your goals"},
	"get_net_worth":     {"Working out your net worth...", "Worked out your net worth"},
	"list_reviews":      {"Checking what's waiting...", "Checked what's waiting"},
}

// ChatTools are the budget tools as the chat's own.
func ChatTools(budget *BudgetTools) []Tool {
	out := make([]Tool, 0, len(budget.list))
	for _, tool := range budget.list {
		labels, ok := chatLabels[tool.Name]
		if !ok {
			panic("no chat label for " + tool.Name)
		}
		out = append(out, chatTool{labels, budget, tool})
	}
	return out
}

func (t chatTool) Definition() sharedModel.ToolDefiniton {
	return sharedModel.ToolDefiniton{Name: t.tool.Name, Description: t.tool.Description, InputSchema: chatSchema(t.tool.Input)}
}

// chatSchema keeps what the model providers take. An optional list is "null or
// array" in a Go schema, which some of them refuse.
func chatSchema(in *jsonschema.Schema) sharedModel.ToolSchema {
	out := sharedModel.ToolSchema{Type: in.Type, Description: in.Description, Required: in.Required}
	for _, kind := range in.Types {
		if kind != "null" {
			out.Type = cmp.Or(out.Type, kind)
		}
	}
	if len(in.Enum) > 0 {
		out.Enum = &in.Enum
	}
	if in.Items != nil {
		items := chatSchema(in.Items)
		out.Items = &items
	}
	if out.Type == "object" {
		out.Properties = make(map[string]sharedModel.ToolSchema, len(in.Properties))
		for name, property := range in.Properties {
			out.Properties[name] = chatSchema(property)
		}
	}
	return out
}

func (t chatTool) Execute(ctx context.Context, call sharedModel.ToolCall) (*sharedModel.ToolResult, error) {
	answer, err := t.tools.Call(ctx, Viewer{Privacy: sharedModel.AgentPrivacyExact, Owner: true}, t.tool.Name, call.Arguments)
	if _, ok := errors.AsType[*InputError](err); ok {
		return nil, err // the model can put it right
	}
	if err != nil {
		return nil, errs.Wrap(errs.CodeToolExecuteFail, "failed to execute "+t.tool.Name, err)
	}
	return jsonToolResult(call, t.tool.Name, answer)
}

// Normalize says how much was found. The figures stay in the answer.
func (t chatTool) Normalize(_ sharedModel.ToolCall, result json.RawMessage) (*sharedModel.ToolResultNormalized, error) {
	var answer struct {
		Result struct {
			Matches []json.RawMessage `json:"matches"`
			Count   int               `json:"count"`
			Rows    []json.RawMessage `json:"rows"`
			Groups  []json.RawMessage `json:"groups"`
			Month   string            `json:"month"`
			Period  *period           `json:"period"`
		} `json:"result"`
	}
	if err := decodeToolResult(t.tool.Name, result, &answer); err != nil {
		return nil, err
	}
	found, value := answer.Result, map[string]any{}
	summary := t.done
	switch t.tool.Name {
	case "find":
		summary = "Found " + pluralizeCount(len(found.Matches), "match", "matches")
	case "list_transactions":
		summary = "Found " + pluralizeCount(found.Count, "transaction", "transactions")
	case "summarize_money":
		if len(found.Rows) > 0 {
			summary += " in " + pluralizeCount(len(found.Rows), "group", "groups")
		}
		if found.Period != nil {
			value["dateRange"] = map[string]string{"start": found.Period.Start, "end": found.Period.End}
		}
	case "get_budget":
		summary += " for " + found.Month
	}
	return normalizedResult(t, summary, value)
}

func pluralizeCount(count int, singular string, plural string) string {
	if count == 1 {
		return "1 " + singular
	}
	return strconv.Itoa(count) + " " + plural
}
