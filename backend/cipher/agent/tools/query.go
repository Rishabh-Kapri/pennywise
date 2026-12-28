package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"

	sq "github.com/Masterminds/squirrel"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// psql is the shared statement builder. Postgres uses $N placeholders; squirrel
// defaults to ?, which pgx would reject.
var psql = sq.StatementBuilder.PlaceholderFormat(sq.Dollar)

// dateRange is the inclusive range the query tools take and echo back.
type dateRange struct {
	End   string `json:"end"`
	Start string `json:"start"`
}

func (d dateRange) isComplete() bool {
	return d.Start != "" && d.End != ""
}

func dateRangeSchema() sharedModel.ToolSchema {
	return sharedModel.ToolSchema{
		Type: "object",
		Properties: map[string]sharedModel.ToolSchema{
			"start": {Type: "string", Description: "Inclusive start date, YYYY-MM-DD."},
			"end":   {Type: "string", Description: "Inclusive end date, YYYY-MM-DD."},
		},
		Required: []string{"start", "end"},
	}
}

// queryToolSchema is the input of a tool that queries a date range: the range,
// a row limit, the entity filters and the tool's own properties.
func queryToolSchema(limit, tagHint string, own map[string]sharedModel.ToolSchema) sharedModel.ToolSchema {
	own["dateRange"] = dateRangeSchema()
	own["limit"] = sharedModel.ToolSchema{Type: "integer", Description: limit}
	for name, hint := range map[string]string{"category": "", "payee": "", "tag": tagHint} {
		own[name+"Name"] = sharedModel.ToolSchema{
			Type: "string",
			Description: "Optional " + name + " filter, matched case-insensitively as a partial name." +
				hint,
		}
	}
	return sharedModel.ToolSchema{Type: "object", Properties: own, Required: []string{"dateRange"}}
}

// queryArgs are the arguments every query tool takes, so a name accepted by one
// is never dropped by another.
type queryArgs struct {
	DateRange dateRange `json:"dateRange"`
	Limit     int       `json:"limit"`
	entityFilters
}

// decodeQueryArgs reads a query tool's arguments into args, whose shared part
// is query, and trims its filters.
func decodeQueryArgs(tool string, raw json.RawMessage, args any, query *queryArgs) error {
	if err := decodeToolArgs(tool, raw, args); err != nil {
		return err
	}
	if !query.DateRange.isComplete() {
		return errs.New(errs.CodeInvalidArgument, "%s requires dateRange.start and dateRange.end", tool)
	}
	for _, name := range []*string{&query.CategoryName, &query.PayeeName, &query.TagName} {
		*name = strings.TrimSpace(*name)
	}
	return nil
}

// rowLimit is the limit the model asked for, or fallback, but at most most.
func rowLimit(asked, fallback, most int) int {
	if asked <= 0 {
		return fallback
	}
	return min(asked, most)
}

// queryRows reads a built query into T, column by column in field order.
func queryRows[T any](ctx context.Context, tx pgx.Tx, query sq.SelectBuilder) ([]T, error) {
	querySQL, args, err := query.ToSql()
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, querySQL, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[T])
}

// transactionScope is which transactions a query tool counts. Defined once so
// every query of get_spending_summary (grouped rows and total) and
// get_top_transactions counts the same set.
//
// Transfers carry a transfer_account_id and are excluded: moving money between
// your own accounts is neither spending nor income. Spending is a negative
// amount outside the system inflow category; income a positive one.
type transactionScope struct {
	budgetID  uuid.UUID
	dates     dateRange
	direction string // directionSpending or directionIncome
	filters   entityFilters
}

func (s transactionScope) apply(query sq.SelectBuilder) sq.SelectBuilder {
	query = query.
		Where(sq.Eq{"t.budget_id": s.budgetID}).
		Where(sq.Eq{"t.deleted": false}).
		Where(sq.Expr(`EXISTS (SELECT 1 FROM accounts budget_account
 WHERE budget_account.id=t.account_id AND budget_account.budget_id=t.budget_id
 AND NOT budget_account.deleted AND budget_account.type IN ('checking','savings','creditCard'))`)).
		Where(sq.NotEq{"t.status": "REJECTED"}). // rejected isn't real money
		Where(sq.GtOrEq{"t.date": s.dates.Start}).
		Where(sq.LtOrEq{"t.date": s.dates.End}).
		Where(sq.Eq{"t.transfer_account_id": nil})
	if s.direction == directionIncome {
		query = query.Where(sq.Gt{"t.amount": 0})
	} else {
		query = query.
			Where(sq.Lt{"t.amount": 0}).
			Where(sq.Expr(`NOT EXISTS (
				SELECT 1 FROM categories sc
				WHERE sc.id = t.category_id AND sc.budget_id = t.budget_id AND sc.is_system
			)`))
	}
	return s.filters.apply(query)
}

// entityFilters are the optional name filters the query tools accept.
//
// Defined once and shared, so get_spending_summary and get_top_transactions
// cannot drift apart. A filter honored by one tool and silently dropped by the
// other is how a tagged question came back with untagged totals.
//
// Tool results echo them back, so the model states the scope of a number
// instead of assuming it got what it asked for.
type entityFilters struct {
	CategoryName string `json:"categoryName,omitempty"`
	PayeeName    string `json:"payeeName,omitempty"`
	TagName      string `json:"tagName,omitempty"`
}

// apply adds a predicate per non-empty filter. An unset filter contributes no
// SQL at all, rather than the "$n = ” OR ..." short-circuit a fixed query
// string needs — which is the reason these are built rather than concatenated.
//
// Each predicate is an EXISTS subquery keyed off t, not a condition on a joined
// alias, so the same filter works on any query aliasing transactions as t
// regardless of which joins that query happens to have.
func (f entityFilters) apply(query sq.SelectBuilder) sq.SelectBuilder {
	if f.CategoryName != "" {
		query = query.Where(sq.Expr(
			`EXISTS (SELECT 1 FROM categories fc
			         WHERE fc.id = t.category_id
			           AND fc.budget_id = t.budget_id
			           AND fc.name ILIKE ?)`,
			"%"+f.CategoryName+"%",
		))
	}
	if f.PayeeName != "" {
		query = query.Where(sq.Expr(
			`EXISTS (SELECT 1 FROM payees fp
			         WHERE fp.id = t.payee_id
			           AND fp.budget_id = t.budget_id
			           AND fp.name ILIKE ?)`,
			"%"+f.PayeeName+"%",
		))
	}
	// tag_ids is a UUID[] column on transactions, not a join table.
	if f.TagName != "" {
		query = query.Where(sq.Expr(
			`EXISTS (SELECT 1 FROM tags ftg
			         WHERE ftg.id = ANY(t.tag_ids)
			           AND ftg.budget_id = t.budget_id
			           AND ftg.deleted = FALSE
			           AND ftg.name ILIKE ?)`,
			"%"+f.TagName+"%",
		))
	}
	return query
}

// defaultToolQueryTimeout bounds any single agent-issued query. The model can
// generate an accidental cross join, and without a server-side timeout that ties
// up a connection long after the chat request is gone.
const defaultToolQueryTimeout = 5 * time.Second

// withBudgetScopedTx runs fn inside a read-only transaction that carries the
// caller's budget in app.budget_id.
//
// Two things are enforced here rather than in the prompt: Postgres rejects
// writes outright in a read-only transaction, and row-level security policies
// keyed on app.budget_id confine reads to a single budget.
//
// Both settings use SET LOCAL, never set_config: migration 00035 takes
// set_config away from the agent role, because a SELECT that calls it could
// point app.budget_id at another budget. SET LOCAL takes no bind parameters,
// so only values with a fixed alphabet are written in: a UUID's String() and
// an integer.
func withBudgetScopedTx(
	ctx context.Context,
	pool *pgxpool.Pool,
	budgetID uuid.UUID,
	fn func(pgx.Tx) error,
) error {
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return err
	}
	// Read-only: nothing to commit, and rollback releases the connection.
	defer func() { _ = tx.Rollback(ctx) }()

	timeoutMillis := strconv.FormatInt(defaultToolQueryTimeout.Milliseconds(), 10)
	if _, err := tx.Exec(ctx, "SET LOCAL statement_timeout = "+timeoutMillis); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "SET LOCAL app.budget_id = '"+budgetID.String()+"'"); err != nil {
		return err
	}

	return fn(tx)
}

// CheckAgentRole reports why pool's role can't be trusted with agent-written
// SQL, or nil when it can. Row-level security only confines a role that is not
// a superuser, can't bypass RLS, is a member of pennywise_agent_ro, is not a
// member of the application's role (which policies exempt), and can't call
// set_config (which would let it move app.budget_id). The login is shared by
// budgets, so it must also lack access to the SQL of other sessions.
func CheckAgentRole(ctx context.Context, pool *pgxpool.Pool, appRole string) error {
	var super, bypass, agentMember, isApp, appMember, canSetConfig, canLock, canSeeActivity bool
	err := pool.QueryRow(ctx, `
		SELECT r.rolsuper, r.rolbypassrls,
		       EXISTS (SELECT 1 FROM pg_roles g WHERE g.rolname = 'pennywise_agent_ro'
		               AND pg_has_role(current_user, g.oid, 'MEMBER')),
		       current_user = $1,
		       EXISTS (SELECT 1 FROM pg_roles a WHERE a.rolname = $1 AND a.rolname <> current_user
		               AND pg_has_role(current_user, a.oid, 'MEMBER')),
		       has_function_privilege(current_user, 'pg_catalog.set_config(text,text,boolean)', 'EXECUTE'),
		       EXISTS (SELECT 1 FROM pg_proc p WHERE p.pronamespace = 'pg_catalog'::regnamespace
		               AND p.proname IN ('pg_advisory_lock', 'pg_try_advisory_lock',
		                                 'pg_advisory_lock_shared', 'pg_try_advisory_lock_shared')
		               AND has_function_privilege(current_user, p.oid, 'EXECUTE')),
		       has_any_column_privilege(current_user, 'pg_catalog.pg_stat_activity', 'SELECT')
		         OR has_function_privilege(current_user, 'pg_catalog.pg_stat_get_activity(integer)', 'EXECUTE')
		         OR has_function_privilege(current_user, 'pg_catalog.pg_stat_get_backend_activity(integer)', 'EXECUTE')
		FROM pg_roles r WHERE r.rolname = current_user`, appRole).
		Scan(&super, &bypass, &agentMember, &isApp, &appMember, &canSetConfig, &canLock, &canSeeActivity)
	if err != nil {
		return fmt.Errorf("check agent role: %w", err)
	}
	switch {
	case super:
		return fmt.Errorf("agent role is a superuser")
	case bypass:
		return fmt.Errorf("agent role has BYPASSRLS")
	case isApp:
		return fmt.Errorf("agent role is the application role")
	case !agentMember:
		return fmt.Errorf("agent role is not a member of pennywise_agent_ro")
	case appMember:
		return fmt.Errorf("agent role is a member of the application role %q", appRole)
	case canLock:
		return fmt.Errorf("agent role can acquire session advisory locks")
	case canSetConfig:
		return fmt.Errorf("agent role can call set_config; run migration 00035 as a superuser")
	case canSeeActivity:
		return fmt.Errorf("agent role can read session activity; check grants and run migration 00080 as a superuser")
	}
	return nil
}
