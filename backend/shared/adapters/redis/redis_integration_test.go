package redis

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	goredis "github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
)

// testRedis skips unless PENNYWISE_TEST_REDIS_URL names a throwaway Redis: the
// tests close other clients' connections.
func testRedis(t *testing.T) *goredis.Client {
	t.Helper()
	url := os.Getenv("PENNYWISE_TEST_REDIS_URL")
	if url == "" {
		t.Skip("PENNYWISE_TEST_REDIS_URL not set")
	}
	options, err := goredis.ParseURL(url)
	require.NoError(t, err)
	client := goredis.NewClient(options)
	t.Cleanup(func() { _ = client.Close() })
	return client
}

func receive[T any](t *testing.T, from <-chan T, msg string) T {
	t.Helper()
	select {
	case got := <-from:
		return got
	case <-time.After(5 * time.Second):
		t.Fatal(msg)
		panic("unreachable")
	}
}

func waitSubscribed(t *testing.T, client *goredis.Client, channel string) {
	t.Helper()
	require.Eventually(t, func() bool {
		n, err := client.PubSubNumSub(context.Background(), channel).Result()
		return err == nil && n[channel] > 0
	}, 5*time.Second, 10*time.Millisecond)
}

func TestListenSaysWhenUpdatesWereMissed(t *testing.T) {
	client, ctx := testRedis(t), t.Context()
	updates := NewJobUpdates(client)
	got, missed := make(chan job.Update, 1), make(chan struct{}, 1)
	go func() {
		_ = updates.Listen(ctx, func(u job.Update) { got <- u }, func() { missed <- struct{}{} })
	}()
	waitSubscribed(t, client, jobUpdatesChannel)

	id := uuid.New()
	require.NoError(t, updates.Notify(ctx, job.Update{JobID: id}))
	require.Equal(t, id, receive(t, got, "no update").JobID)
	require.Empty(t, missed, "nothing was missed yet")

	require.NoError(t, client.Do(ctx, "CLIENT", "KILL", "TYPE", "pubsub").Err())
	receive(t, missed, "not told of the gap")
	require.NoError(t, updates.Notify(ctx, job.Update{JobID: id}))
	receive(t, got, "no update after reconnecting")
}

func TestRunStops(t *testing.T) {
	client, ctx := testRedis(t), t.Context()
	stops, run := NewRunStops(client), uuid.New()
	checks := make(chan struct{}, 5)
	go stops.Watch(ctx, run, func() { checks <- struct{}{} })
	receive(t, checks, "doesn't look for a Stop that came first")

	require.NoError(t, stops.Stop(ctx, uuid.New()))
	require.NoError(t, stops.Stop(ctx, run))
	receive(t, checks, "not told of the Stop")
	require.Empty(t, checks, "another run's Stop is not this one's")
}
