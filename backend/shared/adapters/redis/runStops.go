package redis

import (
	"context"

	goredis "github.com/redis/go-redis/v9"

	"github.com/google/uuid"
)

const runStopsPrefix = "pennywise:agent-stop:"

// RunStops tells whichever cipher instance is answering a chat to stop.
type RunStops struct {
	client goredis.UniversalClient
}

func NewRunStops(client goredis.UniversalClient) RunStops {
	return RunStops{client: client}
}

// Stop says that the run was cancelled. Save that first: watchers read it.
func (s RunStops) Stop(ctx context.Context, runID uuid.UUID) error {
	return s.client.Publish(ctx, runStopsPrefix+runID.String(), "").Err()
}

// Watch calls check when the run may have been cancelled, until ctx is done:
// on a Stop, and each time it starts listening, since one may have come before.
func (s RunStops) Watch(ctx context.Context, runID uuid.UUID, check func()) {
	sub := s.client.Subscribe(ctx, runStopsPrefix+runID.String())
	defer sub.Close()
	received := sub.ChannelWithSubscriptions()
	for {
		select {
		case <-ctx.Done():
			return
		case _, ok := <-received:
			if !ok {
				return
			}
			check()
		}
	}
}
