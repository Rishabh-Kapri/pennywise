package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
)

func TestJobBrokerWatch(t *testing.T) {
	pool := testPool(t)
	broker := NewPgJobBrokerAdapter(pool)
	watcher := broker.(job.Watcher)
	ctx, cancel := context.WithCancel(context.Background())
	woken := make(chan struct{}, 10)
	done := make(chan error, 1)
	go func() { done <- watcher.Watch(ctx, []string{"mine"}, func() { woken <- struct{}{} }) }()
	wakes := func(msg string) {
		t.Helper()
		select {
		case <-woken:
		case <-time.After(5 * time.Second):
			t.Fatal(msg)
		}
	}
	quiet := func(msg string) {
		t.Helper()
		select {
		case <-woken:
			t.Fatal(msg)
		case <-time.After(150 * time.Millisecond):
		}
	}
	enqueue := func(ctx context.Context, queue string, opts ...job.EnqueueOption) {
		t.Helper()
		_, err := broker.Enqueue(ctx, "t", []byte(`{}`), append(opts, job.WithQueue(queue))...)
		require.NoError(t, err)
	}
	wakes("wakes once it is listening")

	enqueue(ctx, "other")
	quiet("another queue's job is not ours")

	// A job queued in a transaction can only be claimed after the commit.
	require.NoError(t, NewDBTxn(pool).Do(ctx, func(ctx context.Context) error {
		enqueue(ctx, "mine")
		quiet("woken before the commit")
		return nil
	}))
	wakes("wakes when a job is queued")

	claimed, err := broker.ClaimJob(ctx, []string{"mine"}, []string{"t"}, "w")
	require.NoError(t, err)
	quiet("a claim is not a new job")
	due, err := watcher.NextDue(ctx, []string{"mine"}, []string{"t"})
	require.NoError(t, err)
	require.Nil(t, due)

	claim := job.Claim{JobID: claimed.ID, WorkerID: "w", Attempt: claimed.Attempt}
	require.NoError(t, broker.MarkPending(ctx, claimed, claim, "boom", time.Now().Add(time.Hour)))
	wakes("wakes for a retry, to learn when it is due")
	due, err = watcher.NextDue(ctx, []string{"mine"}, []string{"t"})
	require.NoError(t, err)
	require.InDelta(t, time.Hour, *due, float64(time.Minute))

	cancel()
	require.Error(t, <-done)
}
