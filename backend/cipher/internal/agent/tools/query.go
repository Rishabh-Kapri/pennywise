package tools

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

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
		return fmt.Errorf("agent role can read session activity; check grants and run migration 00081 as a superuser")
	}
	return nil
}
