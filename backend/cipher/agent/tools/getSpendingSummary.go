package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"

	sq "github.com/Masterminds/squirrel"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	spendingSummaryToolName     = "get_spending_summary"
	spendingSummaryDefaultLimit = 25
	spendingSummaryMaxLimit     = 100
)

// Grouping dimensions. The query for each is a fixed string chosen by this
// value — the dimension is never interpolated into SQL.
const (
	groupByCategory = "category"
	groupByPayee    = "payee"
	groupByTag      = "tag"
)

type GetSpendingSummaryTool struct {
	toolLabels
	db *pgxpool.Pool
}

type spendingSummaryArgs struct {
	queryArgs
	GroupBy string `json:"groupBy"`
}

// spendingSummaryRow lists its fields in the grouped query's column order.
type spendingSummaryRow struct {
	Name             string  `json:"name"`
	Total            float64 `json:"total"`
	TransactionCount int     `json:"transactionCount"`
}

type spendingSummaryResult struct {
	GroupBy   string    `json:"groupBy"`
	DateRange dateRange `json:"dateRange"`
	// Filters echoes back what was actually applied, so the model states the
	// scope of a number rather than inferring it from what it asked for.
	Filters   entityFilters        `json:"filters,omitzero"`
	Total     float64              `json:"total"`
	Rows      []spendingSummaryRow `json:"rows"`
	Truncated bool                 `json:"truncated,omitempty"`
	Note      string               `json:"note,omitempty"`
}

func NewGetSpendingSummaryTool(db *pgxpool.Pool) Tool {
	return GetSpendingSummaryTool{toolLabels: toolLabels{"Summarizing spending...", "Summarized spending"}, db: db}
}

func (t GetSpendingSummaryTool) Definition() sharedModel.ToolDefiniton {
	schema := queryToolSchema(
		fmt.Sprintf("Maximum groups to return, ordered by amount spent descending. Default %d, maximum %d.",
			spendingSummaryDefaultLimit, spendingSummaryMaxLimit),
		" Use this to restrict a summary to one tag, e.g. spending by category within a trip tag; "+
			"groupBy \"tag\" instead breaks the range down across all tags.",
		map[string]sharedModel.ToolSchema{"groupBy": {
			Type:        "string",
			Enum:        &[]any{groupByCategory, groupByPayee, groupByTag},
			Description: "Dimension to group spending by.",
		}},
	)
	schema.Required = append(schema.Required, "groupBy")
	return sharedModel.ToolDefiniton{
		Name: spendingSummaryToolName,
		Description: "Return total spending in a date range, grouped by category, payee, or tag, " +
			"optionally filtered by category, payee, or tag, ordered by amount spent. " +
			"Prefer this over execute_sql for any 'how much did I spend on X' " +
			"or 'what did I spend the most on' question. Amounts are positive numbers representing money spent. " +
			"Transfers between accounts and income are excluded.",
		InputSchema: schema,
	}
}

// spendingSummaryGroupQuery builds the grouped breakdown. The grouping dimension
// selects a fixed name and join — it is never interpolated into SQL.
//
// Spending is stored as a negative amount, so totals are negated to read as
// positive "money spent". Every query here uses the same spending scope: a
// total over a wider set than the rows beneath it is worse than no total at
// all, because every percentage the model derives from it is wrong.
//
// They read transaction_lines, where each part of a split payment is its own
// row, so a category gets only its share.
func spendingSummaryGroupQuery(groupBy string, scope transactionScope, limit uint64) (sq.SelectBuilder, error) {
	var name string
	query := psql.Select().From("transaction_lines t")
	switch groupBy {
	case groupByCategory:
		name = "COALESCE(c.name, 'Uncategorized')"
		query = query.LeftJoin("categories c ON c.id = t.category_id AND c.budget_id = t.budget_id")
	case groupByPayee:
		name = "COALESCE(p.name, 'Unknown payee')"
		query = query.LeftJoin("payees p ON p.id = t.payee_id AND p.budget_id = t.budget_id")
	case groupByTag:
		// tag_ids is a UUID[] column on transactions, not a join table.
		name = "tg.name"
		query = query.Join("tags tg ON tg.id = ANY(t.tag_ids) AND tg.budget_id = t.budget_id AND tg.deleted = FALSE")
	default:
		return sq.SelectBuilder{}, errs.New(
			errs.CodeInvalidArgument,
			"get_spending_summary groupBy must be one of category, payee, tag; got %q",
			groupBy,
		)
	}
	return scope.apply(query).
		Columns(name+" AS name", "-SUM(t.amount) AS total", "COUNT(DISTINCT t.id) AS transaction_count").
		GroupBy(name).
		OrderBy("total DESC").
		Limit(limit), nil
}

// spendingSummaryTotalQuery is the true total for the range and filters. It is
// computed separately from the grouped rows so a truncating limit cannot make
// the reported total wrong, and so tag grouping (where one transaction can
// appear under several tags) still has an unambiguous overall figure.
func spendingSummaryTotalQuery(scope transactionScope) sq.SelectBuilder {
	return scope.apply(psql.Select("COALESCE(-SUM(t.amount), 0)").From("transaction_lines t"))
}

func (t GetSpendingSummaryTool) Execute(
	ctx context.Context,
	call sharedModel.ToolCall,
) (*sharedModel.ToolResult, error) {
	var args spendingSummaryArgs
	if err := decodeQueryArgs(spendingSummaryToolName, call.Arguments, &args, &args.queryArgs); err != nil {
		return nil, err
	}

	limit := rowLimit(args.Limit, spendingSummaryDefaultLimit, spendingSummaryMaxLimit)
	budgetID := utils.MustBudgetID(ctx)
	scope := transactionScope{budgetID: budgetID, dates: args.DateRange, direction: directionSpending, filters: args.entityFilters}

	groupQuery, err := spendingSummaryGroupQuery(args.GroupBy, scope, uint64(limit))
	if err != nil {
		return nil, err
	}

	totalSQL, totalArgs, err := spendingSummaryTotalQuery(scope).ToSql()
	if err != nil {
		return nil, errs.Wrap(errs.CodeInternalError, "build get_spending_summary total query", err)
	}

	result := spendingSummaryResult{GroupBy: args.GroupBy, DateRange: args.DateRange, Filters: args.entityFilters}

	err = withBudgetScopedTx(ctx, t.db, budgetID, func(tx pgx.Tx) (err error) {
		if err := tx.QueryRow(ctx, totalSQL, totalArgs...).Scan(&result.Total); err != nil {
			return err
		}
		result.Rows, err = queryRows[spendingSummaryRow](ctx, tx, groupQuery)
		return err
	})
	if err != nil {
		return nil, errs.Wrap(errs.CodeToolExecuteFail, "failed to execute get_spending_summary", err)
	}

	if len(result.Rows) >= limit {
		result.Truncated = true
		result.Note = fmt.Sprintf("Showing the top %d groups only; total reflects all spending in the range.", limit)
	}
	if len(result.Rows) == 0 && scope.filters != (entityFilters{}) {
		// "No spending" and "the filter matched nothing" look identical in an
		// empty result set. Say which, so the model reports an unmatched tag as
		// an unmatched tag instead of as zero spend.
		result.Note = strings.TrimSpace(result.Note +
			" No transactions matched the requested filter; the filter names may not exist in this budget. Use get_budget_info to list the real category, payee, and tag names.")
	}
	if args.GroupBy == groupByTag {
		// A transaction can carry several tags, so per-tag totals legitimately sum
		// to more than the range total. Say so rather than let the model "correct"
		// the discrepancy.
		result.Note = strings.TrimSpace(result.Note +
			" A transaction with multiple tags is counted under each of them, so per-tag totals can add up to more than the overall total.")
	}

	return jsonToolResult(call, spendingSummaryToolName, result)
}

func (t GetSpendingSummaryTool) Normalize(
	call sharedModel.ToolCall,
	result json.RawMessage,
) (*sharedModel.ToolResultNormalized, error) {
	var summary spendingSummaryResult
	if err := decodeToolResult(spendingSummaryToolName, result, &summary); err != nil {
		return nil, err
	}

	normalized := map[string]any{
		"groupBy":    summary.GroupBy,
		"groupCount": len(summary.Rows),
		"dateRange":  summary.DateRange,
	}
	if summary.Filters != (entityFilters{}) {
		normalized["filters"] = summary.Filters
	}
	groups := pluralizeCount(len(summary.Rows), "group", "groups")
	return normalizedResult(t, fmt.Sprintf("Grouped by %s across %s", summary.GroupBy, groups), normalized)
}
