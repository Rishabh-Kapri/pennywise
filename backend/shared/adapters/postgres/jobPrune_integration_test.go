package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
)

func TestPruneClearsOnlyOldFinishedTrees(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	broker, store := NewPgJobBrokerAdapter(pool), NewPgJobStoreAdapter(pool)
	budget, other := newSeed(t, pool).budgetID, newSeed(t, pool).budgetID
	scope := job.JobScope{BudgetID: budget, Accounts: []string{"me@example.test"}}
	exec := func(sql string, args ...any) {
		t.Helper()
		_, err := pool.Exec(ctx, sql, args...)
		require.NoError(t, err)
	}
	// Each tree is a sync, the email it found and that email's report.
	type tree struct{ sync, message, report uuid.UUID }
	enqueue := func(jobType, key string, opts ...job.EnqueueOption) job.EnqueueResult {
		t.Helper()
		payload := `{"account":"Me@example.test","text":"SECRET"}`
		res, err := broker.Enqueue(ctx, jobType, []byte(payload), append(opts, job.WithQueue("prune"), job.WithIdempotencyKey(key))...)
		require.NoError(t, err)
		return res
	}
	build := func(name, age, status string) (out tree) {
		t.Helper()
		out.sync = enqueue(model.JobTypeMailboxChanged, name+"-sync").JobID
		under := []job.EnqueueOption{job.WithRootJobID(&out.sync), job.WithParentID(&out.sync), job.WithBudgetID(&budget)}
		out.message = enqueue(model.JobTypeMessageReceived, name, under...).JobID
		out.report = enqueue(model.JobTypePipelineReport, name+"-report", under...).JobID
		ids := []uuid.UUID{out.sync, out.message, out.report}
		exec(`UPDATE jobs SET status = 'succeeded', result = '{"text":"SECRET"}', updated_at = now() - $2::interval WHERE id = ANY($1)`, ids, age)
		exec(`UPDATE jobs SET status = $2::job_status, last_error = 'SECRET' WHERE id = $1`, out.message, status)
		exec(`INSERT INTO job_events (job_id, type, status, attempt, actor, error) SELECT unnest($1::uuid[]), 'completed', 'succeeded', 1, 'w', 'SECRET'`, ids)
		return out
	}
	old, recent := build("old", "31 days", "succeeded"), build("recent", "29 days", "succeeded")
	failed, queued := build("failed", "90 days", "dead"), build("queued", "90 days", "queued")
	dismissed, parked := build("dismissed", "90 days", "dead"), build("parked", "90 days", "succeeded")
	mixed := build("mixed", "90 days", "succeeded")
	exec(`UPDATE jobs SET deleted_at = updated_at WHERE id = $1`, dismissed.message)
	exec(`UPDATE jobs SET updated_at = now() WHERE id = $1`, mixed.report)
	exec(`INSERT INTO inbound_messages (budget_id, source, provider, external_id, status, outcome, review, report_job_id, reported_at)
		VALUES ($1, 'email', 'gmail', 'parked', 'needs_review', 'needs_review', '{}', $2, now())`, budget, parked.report)

	// A bill shows the email it came from.
	billed := build("billed", "90 days", "succeeded")
	exec(`INSERT INTO inbound_messages (budget_id, source, provider, external_id, status, outcome, report_job_id, reported_at)
		VALUES ($1, 'email', 'gmail', 'billed', 'done', 'bill', $2, now())`, budget, billed.report)
	exec(`INSERT INTO bills (budget_id, period, party, due_date, billed, source_key) VALUES ($1, '2026-01-01', 'Power', '2026-01-01', 10, 'email:gmail:billed')`, budget)
	// Another budget's email in the same mailbox, once beside ours in one sync.
	theirs, both := build("theirs", "90 days", "succeeded"), build("both", "90 days", "succeeded")
	exec(`UPDATE jobs SET budget_id = $2 WHERE id = ANY($1)`, []uuid.UUID{theirs.message, theirs.report, both.report}, other)

	// The old message's step called a model.
	var run uuid.UUID
	require.NoError(t, pool.QueryRow(ctx, `WITH u AS (INSERT INTO auth_users DEFAULT VALUES RETURNING id)
		INSERT INTO agent_runs (agent_key, user_id, budget_id) SELECT 'pipeline', id, $1 FROM u RETURNING id`, budget).Scan(&run))
	exec(`UPDATE jobs SET agent_run_id = $2 WHERE id = $1`, old.message, run)
	exec(`WITH u AS (INSERT INTO llm_usage (budget_id, agent_run_id, purpose, provider, model, latency_ms, status)
		VALUES ($1, $2, 'pipeline_check', 'ollama', 'm', 1, 'ok') RETURNING id)
		INSERT INTO llm_requests (usage_id, filter, parts) SELECT id, 'exact', '[{"text":"SECRET"}]' FROM u`, budget, run)

	before := time.Now().Add(-30 * 24 * time.Hour)
	total := 0
	for {
		n, err := store.Prune(ctx, scope, before, 1) // a tree at a time
		require.NoError(t, err)
		if n == 0 {
			break
		}
		total += n
	}
	require.Equal(t, 7, total, "old, dismissed and our one email of both")

	count := func(sql string, args ...any) (n int) {
		t.Helper()
		require.NoError(t, pool.QueryRow(ctx, sql, args...).Scan(&n))
		return n
	}
	for name, tr := range map[string]tree{"old": old, "dismissed": dismissed} {
		ids := []uuid.UUID{tr.sync, tr.message, tr.report}
		require.Zero(t, count(`SELECT count(*) FROM jobs j WHERE id = ANY($1) AND (j::text LIKE '%SECRET%' AND type NOT LIKE 'mailbox.%' OR deleted_at IS NULL OR result IS NOT NULL)`, ids), name)
		require.Zero(t, count(`SELECT count(*) FROM job_events WHERE job_id = ANY($1)`, ids), name)
	}
	require.Equal(t, 1, count(`SELECT count(*) FROM jobs WHERE id = $1 AND payload->>'account' = 'Me@example.test'`, old.sync), "removing a user finds it by account")
	require.Zero(t, count(`SELECT count(*) FROM llm_requests q JOIN llm_usage u ON u.id = q.usage_id WHERE u.agent_run_id = $1`, run))
	require.Equal(t, 1, count(`SELECT count(*) FROM llm_usage WHERE agent_run_id = $1`, run), "its tokens and cost stay")
	for name, tr := range map[string]tree{"recent": recent, "failed": failed, "queued": queued, "parked": parked, "mixed": mixed, "billed": billed, "theirs": theirs} {
		require.Equal(t, 3, count(`SELECT count(*) FROM jobs WHERE id = ANY($1) AND payload->>'text' = 'SECRET' AND result IS NOT NULL AND pruned_at IS NULL`,
			[]uuid.UUID{tr.sync, tr.message, tr.report}), name)
	}

	require.Equal(t, 1, count(`SELECT count(*) FROM jobs WHERE id = ANY($1) AND pruned_at IS NOT NULL`, []uuid.UUID{both.sync, both.message, both.report}))
	require.Equal(t, 1, count(`SELECT count(*) FROM jobs WHERE id = $1 AND deleted_at IS NULL`, both.sync), "the other budget still sees its sync")

	// The same email arriving again is still a duplicate.
	again := enqueue(model.JobTypeMessageReceived, "old", job.WithBudgetID(&budget))
	require.True(t, again.Duplicate)
	require.Equal(t, old.message, again.JobID)
}
