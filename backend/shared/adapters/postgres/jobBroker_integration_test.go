package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/google/uuid"
)

// The broker as factory.ConnectJob builds it: Postgres adapter wrapped in
// ObservedBroker, history in job_events through the Postgres JobLog.
func TestJobBrokerLifecycle(t *testing.T) {
	pool := testPool(t)
	ctx := utils.WithCorrelationID(utils.WithLocalService(context.Background(), "ingest"), "corr-1")
	broker := job.NewObservedBroker(NewPgJobBrokerAdapter(pool), NewPgJobLogAdapter(pool))
	jobType := "test.lifecycle"
	// A queue of its own keeps other tests' jobs out of the claim.
	queue := "test-" + time.Now().Format("150405.000000")

	// Enqueue twice with one key: one job.
	first, err := broker.Enqueue(ctx, jobType, []byte(`{"n":1}`), job.WithIdempotencyKey("k1"), job.WithQueue(queue))
	require.NoError(t, err)
	again, err := broker.Enqueue(ctx, jobType, []byte(`{"n":1}`), job.WithIdempotencyKey("k1"), job.WithQueue(queue))
	if err != nil || !again.Duplicate || again.JobID != first.JobID {
		t.Fatalf("dedupe: %+v, %v", again, err)
	}

	// Another queue never sees it.
	if _, err := broker.ClaimJob(ctx, []string{queue + "-other"}, nil, "worker-x"); !errs.HasCode(err, errs.CodeJobsUnavailable) {
		t.Fatalf("other queue: err = %v", err)
	}
	// Without a queue, Enqueue is refused.
	if _, err := broker.Enqueue(ctx, jobType, []byte(`{}`)); !errs.HasCode(err, errs.CodeJobInvalidOption) {
		t.Fatalf("no queue: err = %v", err)
	}
	// The same key on another queue is a separate copy (fan-out).
	copy, err := broker.Enqueue(ctx, jobType, []byte(`{"n":1}`), job.WithIdempotencyKey("k1"), job.WithQueue(queue+"-fanout"))
	if err != nil || copy.Duplicate || copy.JobID == first.JobID {
		t.Fatalf("fan-out copy: %+v, %v", copy, err)
	}

	claimed, err := broker.ClaimJob(ctx, []string{queue + "-unused", queue}, nil, "worker-1")
	require.NoError(t, err)
	if claimed.ID != first.JobID || claimed.Queue != queue {
		t.Fatalf("claimed %+v, want job %s on %s", claimed, first.JobID, queue)
	}
	if claimed.Status != job.RunningJobStatus || claimed.Attempt != 1 ||
		claimed.Metadata.CorrelationID != "corr-1" || claimed.Metadata.OriginService != "ingest" {
		t.Fatalf("claimed = %+v", claimed)
	}

	claim := job.Claim{JobID: claimed.ID, WorkerID: "worker-1", Attempt: claimed.Attempt}
	require.NoError(t, broker.MarkCompleted(ctx, claim, []byte(`{"ok":true}`), 1500*time.Millisecond))
	// The claim is spent: a second write is refused.
	if err := broker.MarkDead(ctx, claim, "late", "late"); !errs.HasCode(err, errs.CodeJobClaimLost) {
		t.Fatalf("after completion: err = %v", err)
	}

	var status string
	require.NoError(t, pool.QueryRow(ctx, `SELECT status FROM jobs WHERE id = $1`, first.JobID).Scan(&status))
	require.EqualValues(t, "succeeded", status, "status")

	rows, err := pool.Query(ctx, `SELECT type, actor FROM job_events WHERE job_id = $1 ORDER BY id`, first.JobID)
	require.NoError(t, err)
	defer rows.Close()
	var got []string
	for rows.Next() {
		var typ, actor string
		require.NoError(t, rows.Scan(&typ, &actor))
		got = append(got, typ+"/"+actor)
	}
	want := []string{"enqueued/ingest", "claimed/worker-1", "completed/worker-1"}
	if len(got) != len(want) {
		t.Fatalf("events = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("events = %v, want %v", got, want)
		}
	}
}

// A claim only takes the types asked for, starts with no progress from an
// earlier attempt, and a release gives the attempt back.
func TestJobBroker_ClaimFiltersTypesAndReleaseKeepsTheAttempt(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	broker := NewPgJobBrokerAdapter(pool)
	queue := "test-claim-" + time.Now().Format("150405.000000")

	res, err := broker.Enqueue(ctx, "test.wanted", []byte(`{}`), job.WithQueue(queue))
	require.NoError(t, err)
	if _, err := broker.ClaimJob(ctx, []string{queue}, []string{"test.other"}, "w"); !errs.HasCode(err, errs.CodeJobsUnavailable) {
		t.Fatalf("a worker without the handler claimed it: %v", err)
	}

	claimed, err := broker.ClaimJob(ctx, []string{queue}, []string{"test.wanted"}, "w")
	require.NoError(t, err)
	claim := job.Claim{JobID: res.JobID, WorkerID: "w", Attempt: claimed.Attempt}
	require.NoError(t, broker.UpdateProgress(ctx, claim, []byte(`{"step":"half"}`)))
	require.NoError(t, broker.ReleaseClaim(ctx, claim, "shutdown"))
	if err := broker.Heartbeat(ctx, claim); !errs.HasCode(err, errs.CodeJobClaimLost) {
		t.Fatalf("the released claim still heartbeats: %v", err)
	}

	again, err := broker.ClaimJob(ctx, []string{queue}, nil, "w2")
	require.NoError(t, err)
	if again.ID != res.JobID || again.Attempt != 1 {
		t.Fatalf("reclaimed %s attempt %d, want %s attempt 1", again.ID, again.Attempt, res.JobID)
	}
	require.Nil(t, again.Progress, "progress from the stopped attempt survived")

	claim = job.Claim{JobID: res.JobID, WorkerID: "w2", Attempt: again.Attempt}
	if err := broker.Postpone(ctx, claim, "the machine is off", time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := broker.ClaimJob(ctx, []string{queue}, nil, "w3"); !errs.HasCode(err, errs.CodeJobsUnavailable) {
		t.Fatalf("a postponed job ran early: %v", err)
	}
	var attempt int
	var reason string
	if err := pool.QueryRow(ctx, `SELECT attempt, last_error FROM jobs WHERE id = $1`, res.JobID).Scan(&attempt, &reason); err != nil {
		t.Fatal(err)
	}
	if attempt != 0 || reason != "the machine is off" {
		t.Fatalf("attempt %d, last error %q", attempt, reason)
	}
}

// A row that can't be decoded is retired at claim time, not left running
// with no worker on it.
func TestJobBroker_ClaimRetiresAnUnreadableRow(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	broker := NewPgJobBrokerAdapter(pool)
	queue := "test-bad-" + time.Now().Format("150405.000000")

	res, err := broker.Enqueue(ctx, "test.bad", []byte(`{}`), job.WithQueue(queue))
	require.NoError(t, err)
	mustExec(t, pool, `UPDATE jobs SET metadata = '[1, 2]' WHERE id = $1`, res.JobID)
	if _, err := broker.ClaimJob(ctx, []string{queue}, nil, "w"); !errs.HasCode(err, errs.CodeJobsUnavailable) {
		t.Fatalf("claim: %v", err)
	}
	var status string
	require.NoError(t, pool.QueryRow(ctx, `SELECT status FROM jobs WHERE id = $1`, res.JobID).Scan(&status))
	require.EqualValues(t, "dead", status, "status")
}

// The reaper reports each job it moves, and the history records it.
func TestJobBroker_ReaperReportsWhatItMoved(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	broker := job.NewObservedBroker(NewPgJobBrokerAdapter(pool), NewPgJobLogAdapter(pool))
	store := NewPgJobStoreAdapter(pool)
	queue := "test-reap-" + time.Now().Format("150405.000000")

	retry, err := broker.Enqueue(ctx, "test.reap", []byte(`{}`), job.WithQueue(queue),
		func(o *job.EnqueueOptions) { o.MaxAttempts = 2 })
	require.NoError(t, err)
	last, err := broker.Enqueue(ctx, "test.reap", []byte(`{}`), job.WithQueue(queue),
		func(o *job.EnqueueOptions) { o.MaxAttempts = 1 })
	require.NoError(t, err)
	for range 2 {
		if _, err := broker.ClaimJob(ctx, []string{queue}, nil, "gone-worker"); err != nil {
			t.Fatal(err)
		}
	}
	mustExec(t, pool, `UPDATE jobs SET heartbeat_at = now() - interval '1 hour'
		WHERE id = ANY($1)`, []uuid.UUID{retry.JobID, last.JobID})

	reaped, err := broker.RequeueStaleRunning(ctx, 30*time.Minute, "reaper")
	require.NoError(t, err)
	got := map[uuid.UUID]job.ReapedJob{}
	for _, r := range reaped {
		got[r.JobID] = r
	}
	if r := got[retry.JobID]; r.Status != job.QueuedJobStatus || r.LockedBy != "gone-worker" || r.Attempt != 1 {
		t.Fatalf("retry job = %+v", r)
	}
	if r := got[last.JobID]; r.Status != job.DeadJobStatus {
		t.Fatalf("last-attempt job = %+v", r)
	}

	for id, want := range map[uuid.UUID]job.JobEventType{retry.JobID: job.EventReaped, last.JobID: job.EventDead} {
		events, err := store.ListEvents(ctx, id)
		require.NoError(t, err)
		if n := len(events); n == 0 || events[n-1].Type != want || events[n-1].Actor != "reaper" {
			t.Fatalf("events for %s = %+v, want last %s", id, events, want)
		}
	}
}

func TestBulkRetryMailboxScope(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	budget := newSeed(t, pool).budgetID
	broker := NewPgJobBrokerAdapter(pool)
	store := NewPgJobStoreAdapter(pool)
	code := uuid.NewString()
	for _, kind := range []string{model.JobTypeMailboxChanged, model.JobTypeMailboxBackfill, model.JobTypeMessageExtract} {
		opts := []job.EnqueueOption{job.WithQueue(code)}
		if kind != model.JobTypeMailboxChanged {
			opts = append(opts, job.WithBudgetID(&budget))
		}
		result, err := broker.Enqueue(ctx, kind, []byte(`{"account":"a@example.org"}`), opts...)
		require.NoError(t, err)
		mustExec(t, pool, "UPDATE jobs SET status='dead', last_error=$2 WHERE id=$1", result.JobID, code+": failed")
	}
	editor := job.JobScope{BudgetID: budget, ExcludeMailboxBackfill: true}
	if n, err := store.RetryDeadByCode(ctx, editor, code, "editor", 10); err != nil || n != 1 {
		t.Fatalf("editor retried %d: %v", n, err)
	}
	owner := job.JobScope{BudgetID: budget, Accounts: []string{"a@example.org"}}
	if n, err := store.RetryDeadByCode(ctx, owner, code, "owner", 10); err != nil || n != 2 {
		t.Fatalf("owner retried %d: %v", n, err)
	}
}
