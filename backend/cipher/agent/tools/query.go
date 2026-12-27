package tools

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// psql is the shared statement builder. Postgres uses $N placeholders; squirrel
// defaults to ?, which pgx would reject.
var psql = sq.StatementBuilder.PlaceholderFormat(sq.Dollar)

// transactionScope is which transactions a query tool counts. Defined once so
// every query of get_spending_summary (grouped rows and total) and
// get_top_transactions counts the same set.
//
// Transfers carry a transfer_account_id and are excluded: moving money between
// your own accounts is neither spending nor income. Spending is a negative
// amount outside the system inflow category; income a positive one.
type transactionScope struct {
	budgetID  uuid.UUID
	start     string
	end       string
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
		Where(sq.GtOrEq{"t.date": s.start}).
		Where(sq.LtOrEq{"t.date": s.end}).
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
type entityFilters struct {
	categoryName string
	payeeName    string
	tagName      string
}

func newEntityFilters(categoryName, payeeName, tagName string) entityFilters {
	return entityFilters{
		categoryName: strings.TrimSpace(categoryName),
		payeeName:    strings.TrimSpace(payeeName),
		tagName:      strings.TrimSpace(tagName),
	}
}

// apply adds a predicate per non-empty filter. An unset filter contributes no
// SQL at all, rather than the "$n = ” OR ..." short-circuit a fixed query
// string needs — which is the reason these are built rather than concatenated.
//
// Each predicate is an EXISTS subquery keyed off t, not a condition on a joined
// alias, so the same filter works on any query aliasing transactions as t
// regardless of which joins that query happens to have.
func (f entityFilters) apply(query sq.SelectBuilder) sq.SelectBuilder {
	if f.categoryName != "" {
		query = query.Where(sq.Expr(
			`EXISTS (SELECT 1 FROM categories fc
			         WHERE fc.id = t.category_id
			           AND fc.budget_id = t.budget_id
			           AND fc.name ILIKE ?)`,
			"%"+f.categoryName+"%",
		))
	}
	if f.payeeName != "" {
		query = query.Where(sq.Expr(
			`EXISTS (SELECT 1 FROM payees fp
			         WHERE fp.id = t.payee_id
			           AND fp.budget_id = t.budget_id
			           AND fp.name ILIKE ?)`,
			"%"+f.payeeName+"%",
		))
	}
	// tag_ids is a UUID[] column on transactions, not a join table.
	if f.tagName != "" {
		query = query.Where(sq.Expr(
			`EXISTS (SELECT 1 FROM tags ftg
			         WHERE ftg.id = ANY(t.tag_ids)
			           AND ftg.budget_id = t.budget_id
			           AND ftg.deleted = FALSE
			           AND ftg.name ILIKE ?)`,
			"%"+f.tagName+"%",
		))
	}
	return query
}

func (f entityFilters) any() bool {
	return f.categoryName != "" || f.payeeName != "" || f.tagName != ""
}

// applied reports the filters actually in force, echoed back in tool results so
// the model states the scope of a number instead of assuming it got what it
// asked for.
func (f entityFilters) applied() map[string]string {
	if !f.any() {
		return nil
	}

	out := map[string]string{}
	for key, value := range map[string]string{
		"categoryName": f.categoryName,
		"payeeName":    f.payeeName,
		"tagName":      f.tagName,
	} {
		if value != "" {
			out[key] = value
		}
	}
	return out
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
		return fmt.Errorf("agent role can read session activity; check grants and run migration 00078 as a superuser")
	}
	return nil
}
