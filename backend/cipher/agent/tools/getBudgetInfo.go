package tools

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"

	sq "github.com/Masterminds/squirrel"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const GetBudgetInfoToolName = "get_budget_info"

// budgetInfoNameCap bounds each name list. An active budget accumulates hundreds
// of payees, and dumping all of them into context crowds out the actual answer.
const budgetInfoNameCap = 200

// budgetInfo is also the query's row: keep the fields in its column order.
type budgetInfo struct {
	Categories []string `json:"categories"`
	PayeeNames []string `json:"payeeNames"`
	TagNames   []string `json:"tagNames"`
}

type budgetToolArgs struct {
	DateRange dateRange `json:"dateRange"`
}

type GetBudgetInfoTool struct {
	toolLabels
	db *pgxpool.Pool
}

func NewGetBudgetInfoTool(db *pgxpool.Pool) Tool {
	return GetBudgetInfoTool{toolLabels: toolLabels{"Loading budget context...", "Loaded budget context"}, db: db}
}

func (t GetBudgetInfoTool) Definition() sharedModel.ToolDefiniton {
	return sharedModel.ToolDefiniton{
		Name:        GetBudgetInfoToolName,
		Description: "Return the category, payee, and tag names the user actually used in a specific date range. Use this to discover what entities exist before answering questions about them. Only call this tool when the date range is known.",
		InputSchema: sharedModel.ToolSchema{
			Type: "object",
			Properties: map[string]sharedModel.ToolSchema{
				"dateRange": {
					Type: "object",
					Properties: map[string]sharedModel.ToolSchema{
						"start": {
							Type:        "string",
							Description: "Start date to query from. Empty string when not applicable.",
						},
						"end": {
							Type:        "string",
							Description: "End date to query to. Empty string when not applicable.",
						},
					},
					Required: []string{"start", "end"},
				},
			},
			Required: []string{"dateRange"},
		},
	}
}

func budgetNamesQuery(budgetID uuid.UUID, dates dateRange, limit uint64) sq.SelectBuilder {
	base := func(columns ...string) sq.SelectBuilder {
		return sq.
			Select(columns...).
			From("transaction_lines t").
			Where(sq.Eq{"t.budget_id": budgetID}).
			Where(sq.GtOrEq{"t.date": dates.Start}).
			Where(sq.LtOrEq{"t.date": dates.End}).
			Where(sq.Eq{"t.deleted": false})
	}

	categories := base("DISTINCT c.name").
		Join(`
			categories c
				ON c.id = t.category_id
				AND c.budget_id = t.budget_id
		`).
		Where(sq.Eq{
			"c.is_system": false,
			"c.hidden":    false,
			"c.deleted":   false,
		}).
		Where(sq.NotEq{"c.name": nil}).
		OrderBy("c.name").
		Limit(limit)

	payees := base("DISTINCT p.name").
		Join(`
			payees p
				ON p.id = t.payee_id
				AND p.budget_id = t.budget_id
		`).
		Where(sq.Eq{"p.deleted": false}).
		Where(sq.NotEq{"p.name": nil}).
		OrderBy("p.name").
		Limit(limit)

	tags := base("DISTINCT tg.name").
		Join(`
			tags tg
				ON tg.id = ANY(t.tag_ids)
				AND tg.budget_id = t.budget_id
		`).
		Where(sq.Eq{"tg.deleted": false}).
		Where(sq.NotEq{"tg.name": nil}).
		OrderBy("tg.name").
		Limit(limit)

	return psql.
		Select().
		Column(sq.Expr("ARRAY(?) AS categories", categories)).
		Column(sq.Expr("ARRAY(?) AS payees", payees)).
		Column(sq.Expr("ARRAY(?) AS tags", tags))
}

func (t GetBudgetInfoTool) Execute(ctx context.Context, call sharedModel.ToolCall) (*sharedModel.ToolResult, error) {
	var args budgetToolArgs
	if err := decodeToolArgs(GetBudgetInfoToolName, call.Arguments, &args); err != nil {
		return nil, err
	}
	if !args.DateRange.isComplete() {
		return nil, errs.New(errs.CodeToolExecuteFail, "date range is required")
	}

	budgetID := utils.MustBudgetID(ctx)
	var result []budgetInfo
	err := withBudgetScopedTx(ctx, t.db, budgetID, func(tx pgx.Tx) (err error) {
		result, err = queryRows[budgetInfo](ctx, tx, budgetNamesQuery(budgetID, args.DateRange, budgetInfoNameCap))
		return err
	})
	if err != nil {
		return nil, errs.Wrap(errs.CodeToolExecuteFail, "failed to execute tool get_budget_info", err)
	}

	return jsonToolResult(call, GetBudgetInfoToolName, result)
}

func (t GetBudgetInfoTool) Normalize(
	call sharedModel.ToolCall,
	result json.RawMessage,
) (*sharedModel.ToolResultNormalized, error) {
	var args budgetToolArgs
	if err := decodeDisplayArgs(GetBudgetInfoToolName, call.Arguments, &args); err != nil {
		return nil, err
	}
	var info budgetInfo
	if err := decodeToolResult(GetBudgetInfoToolName, result, &info); err != nil {
		return nil, err
	}

	categoryCount := len(info.Categories)
	payeeCount := len(info.PayeeNames)
	tagCount := len(info.TagNames)

	found := make([]string, 0, 3)
	if categoryCount > 0 {
		found = append(found, pluralizeCount(categoryCount, "category", "categories"))
	}
	if payeeCount > 0 {
		found = append(found, pluralizeCount(payeeCount, "payee", "payees"))
	}
	if tagCount > 0 {
		found = append(found, pluralizeCount(tagCount, "tag", "tags"))
	}

	summary := "Loaded budget context"
	if len(found) > 0 {
		summary = "Found " + joinWithAnd(found)
	}

	normalized := map[string]any{
		"categoryCount": categoryCount,
		"payeeCount":    payeeCount,
		"tagCount":      tagCount,
	}
	if args.DateRange != (dateRange{}) {
		normalized["dateRange"] = args.DateRange
	}
	return normalizedResult(t, summary, normalized)
}

func pluralizeCount(count int, singular string, plural string) string {
	if count == 1 {
		return "1 " + singular
	}
	return strconv.Itoa(count) + " " + plural
}

// joinWithAnd renders a list as "a", "a and b", or "a, b and c".
func joinWithAnd(items []string) string {
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0]
	default:
		return strings.Join(items[:len(items)-1], ", ") + " and " + items[len(items)-1]
	}
}
