package postgres

import (
	"context"
	"time"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
)

// Prune implements [job.JobStore]. A tree goes as a whole, because Run again
// and Review read a message's earlier jobs. It stays while any job in it
//   - is unfinished, or has failed and wasn't dismissed,
//   - belongs to a message waiting in Review, or
//   - belongs to a message a bill came from: the bill shows its email, and only
//     the job has that.
//
// A mailbox can feed several budgets. Its own job then stays for the others,
// and only this budget's jobs go. Mailbox jobs keep their payload: just the
// account, which is how removing a user finds them.
func (s *jobControl) Prune(ctx context.Context, scope job.JobScope, before time.Time, trees int) (int, error) {
	accounts := scope.Accounts
	if accounts == nil {
		accounts = []string{}
	}
	// The CTEs hand over arrays, so a plan made without statistics can't scan
	// one table again for each row of another.
	n, err := queryValue[int](ctx, s, `
		WITH needed AS MATERIALIZED (
			SELECT COALESCE(array_agg(m.report_job_id), '{}') AS ids FROM inbound_messages m
			WHERE m.budget_id = $1 AND (m.status IN ('needs_review', 'processing') OR EXISTS (
				SELECT 1 FROM bills b WHERE b.budget_id = m.budget_id
					AND b.source_key = m.source || ':' || m.provider || ':' || m.external_id))
		), old AS MATERIALIZED (
			SELECT COALESCE(root_job_id, id) AS root, COALESCE(bool_or(budget_id <> $1), false) AS shared
			FROM jobs
			WHERE pruned_at IS NULL
			GROUP BY 1
			HAVING (bool_or(budget_id = $1)
					OR (bool_and(budget_id IS NULL) AND bool_or(lower(payload->>'account') = ANY($2))))
				AND max(updated_at) FILTER (WHERE budget_id = $1 OR budget_id IS NULL) < $3
				AND bool_and(status IN ('succeeded', 'cancelled') OR (status = 'dead' AND deleted_at IS NOT NULL))
					FILTER (WHERE budget_id = $1 OR budget_id IS NULL)
				AND bool_and(id <> ALL ((SELECT ids FROM needed)::uuid[]))
			LIMIT $4
		), roots AS MATERIALIZED (
			SELECT COALESCE(array_agg(root), '{}') AS every,
				COALESCE(array_agg(root) FILTER (WHERE NOT shared), '{}') AS own
			FROM old
		), pruned AS (
			UPDATE jobs j SET
				payload = CASE WHEN type LIKE 'mailbox.%' THEN payload ELSE '{}' END,
				result = NULL, progress = NULL, last_error = NULL, metadata = '{}',
				deleted_at = COALESCE(deleted_at, now()), pruned_at = now()
			WHERE j.pruned_at IS NULL AND (
				(j.budget_id = $1 AND COALESCE(j.root_job_id, j.id) = ANY ((SELECT every FROM roots)::uuid[]))
				OR (j.budget_id IS NULL AND COALESCE(j.root_job_id, j.id) = ANY ((SELECT own FROM roots)::uuid[])))
			RETURNING j.id, j.agent_run_id
		), events AS (
			DELETE FROM job_events WHERE job_id IN (SELECT id FROM pruned)
		), sent AS (
			-- What the steps sent to a model. llm_usage stays: tokens and cost only.
			DELETE FROM llm_requests q USING llm_usage u
			WHERE q.usage_id = u.id AND u.agent_run_id IN (SELECT agent_run_id FROM pruned)
		)
		SELECT count(*) FROM pruned`, scope.BudgetID, accounts, before, trees)
	if err != nil {
		return 0, errs.Wrap(errs.CodeJobUpdateFailed, "prune old jobs", err)
	}
	return n, nil
}
