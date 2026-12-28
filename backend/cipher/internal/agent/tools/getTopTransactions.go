package tools

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"

	sq "github.com/Masterminds/squirrel"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	topTransactionsToolName     = "get_top_transactions"
	topTransactionsDefaultLimit = 10
	topTransactionsMaxLimit     = 50
)

const (
	directionSpending = "spending"
	directionIncome   = "income"
)

type GetTopTransactionsTool struct {
	toolLabels
	db *pgxpool.Pool
}

type topTransactionsArgs struct {
	queryArgs
	Direction string `json:"direction"`
}

// topTransactionRow lists its fields in topTransactionsQuery's column order.
type topTransactionRow struct {
	Date         string   `json:"date"`
	Amount       float64  `json:"amount"`
	PayeeName    string   `json:"payeeName,omitempty"`
	CategoryName string   `json:"categoryName,omitempty"`
	AccountName  string   `json:"accountName,omitempty"`
	TagNames     []string `json:"tagNames,omitempty"`
	Note         string   `json:"note,omitempty"`
}

type topTransactionsResult struct {
	DateRange dateRange `json:"dateRange"`
	Direction string    `json:"direction"`
	// Filters echoes back what was actually applied, so the model states the
	// scope of a result rather than assuming it got what it asked for.
	Filters      entityFilters       `json:"filters,omitzero"`
	Transactions []topTransactionRow `json:"transactions"`
	Truncated    bool                `json:"truncated,omitempty"`
}

func NewGetTopTransactionsTool(db *pgxpool.Pool) Tool {
	return GetTopTransactionsTool{toolLabels: toolLabels{"Finding transactions...", "Found transactions"}, db: db}
}

func (t GetTopTransactionsTool) Definition() sharedModel.ToolDefiniton {
	return sharedModel.ToolDefiniton{
		Name: topTransactionsToolName,
		Description: "Return the largest individual transactions in a date range, optionally filtered by " +
			"category, payee, or tag. Prefer this over execute_sql for 'what was my biggest purchase', " +
			"'show me my largest transactions', or when the user wants examples behind a total. " +
			"Returns a bounded number of rows, never full history.",
		InputSchema: queryToolSchema(
			fmt.Sprintf("Maximum transactions to return, largest first. Default %d, maximum %d.",
				topTransactionsDefaultLimit, topTransactionsMaxLimit), "",
			map[string]sharedModel.ToolSchema{"direction": {
				Type:        "string",
				Enum:        &[]any{directionSpending, directionIncome},
				Description: "Whether to return spending or income. Defaults to spending.",
			}},
		),
	}
}

// tagNamesColumn is a correlated subquery rather than a join, so a transaction
// carrying three tags stays one row instead of being fanned out and breaking the
// limit.
const tagNamesColumn = `COALESCE(
	         ARRAY(
	           SELECT tg.name FROM tags tg
	           WHERE tg.id = ANY(t.tag_ids) AND tg.budget_id = t.budget_id AND tg.deleted = FALSE
	           ORDER BY tg.name
	         ),
	         ARRAY[]::text[]
	       ) AS tag_names`

// topTransactionsQuery builds the row query. Amounts stay signed in the output
// so the model can tell spend from income, but ordering is by magnitude.
func topTransactionsQuery(scope transactionScope, limit uint64) sq.SelectBuilder {
	// Filtered by category, a split payment counts for that part alone.
	// Otherwise it is one purchase, listed whole with all its categories.
	from, splitNames := "transactions t", `(SELECT string_agg(sc.name, ', ' ORDER BY abs((part->>'amount')::numeric) DESC)
		FROM jsonb_array_elements(t.category_parts) part JOIN categories sc ON sc.id = (part->>'categoryId')::uuid AND sc.budget_id = t.budget_id)`
	if scope.filters.CategoryName != "" {
		from, splitNames = "transaction_lines t", "NULL"
	}
	query := psql.
		Select(
			"t.date",
			"t.amount",
			"COALESCE(p.name, '')  AS payee_name",
			"COALESCE("+splitNames+", c.name, '')  AS category_name",
			"COALESCE(a.name, '')  AS account_name",
			tagNamesColumn,
			"COALESCE(t.note, '')  AS note",
		).
		From(from).
		LeftJoin("payees p     ON p.id = t.payee_id     AND p.budget_id = t.budget_id").
		LeftJoin("categories c ON c.id = t.category_id  AND c.budget_id = t.budget_id").
		LeftJoin("accounts a   ON a.id = t.account_id   AND a.budget_id = t.budget_id")

	return scope.apply(query).
		OrderBy("ABS(t.amount) DESC", "t.date DESC").
		Limit(limit)
}

func (t GetTopTransactionsTool) Execute(
	ctx context.Context,
	call sharedModel.ToolCall,
) (*sharedModel.ToolResult, error) {
	var args topTransactionsArgs
	if err := decodeQueryArgs(topTransactionsToolName, call.Arguments, &args, &args.queryArgs); err != nil {
		return nil, err
	}

	direction := cmp.Or(args.Direction, directionSpending)
	if direction != directionSpending && direction != directionIncome {
		return nil, errs.New(
			errs.CodeInvalidArgument,
			"get_top_transactions direction must be one of spending, income; got %q",
			direction,
		)
	}

	limit := rowLimit(args.Limit, topTransactionsDefaultLimit, topTransactionsMaxLimit)
	budgetID := utils.MustBudgetID(ctx)
	scope := transactionScope{budgetID: budgetID, dates: args.DateRange, direction: direction, filters: args.entityFilters}
	result := topTransactionsResult{DateRange: args.DateRange, Direction: direction, Filters: args.entityFilters}

	err := withBudgetScopedTx(ctx, t.db, budgetID, func(tx pgx.Tx) (err error) {
		result.Transactions, err = queryRows[topTransactionRow](ctx, tx, topTransactionsQuery(scope, uint64(limit)))
		return err
	})
	if err != nil {
		return nil, errs.Wrap(errs.CodeToolExecuteFail, "failed to execute get_top_transactions", err)
	}

	result.Truncated = len(result.Transactions) >= limit

	return jsonToolResult(call, topTransactionsToolName, result)
}

func (t GetTopTransactionsTool) Normalize(
	call sharedModel.ToolCall,
	result json.RawMessage,
) (*sharedModel.ToolResultNormalized, error) {
	var transactions topTransactionsResult
	if err := decodeToolResult(topTransactionsToolName, result, &transactions); err != nil {
		return nil, err
	}

	count := len(transactions.Transactions)
	return normalizedResult(t, "Found "+pluralizeCount(count, "transaction", "transactions"), map[string]any{
		"transactionCount": count,
		"direction":        transactions.Direction,
		"dateRange":        transactions.DateRange,
	})
}
