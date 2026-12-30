package run

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

type runAnswer struct {
	run *sharedModel.AgentRun
	err error
}

func (a runAnswer) GetRun(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (*sharedModel.AgentRun, error) {
	return a.run, a.err
}

func TestWatchRunStopsADeletedOrStoppedChat(t *testing.T) {
	for name, c := range map[string]struct {
		answer runAnswer
		stops  bool
	}{
		"stopped":         {runAnswer{run: &sharedModel.AgentRun{Status: sharedModel.AgentRunStatusCancelled}}, true},
		"deleted":         {runAnswer{err: errs.New(errs.CodeAgentRunNotFound, "agent run not found")}, true},
		"running":         {runAnswer{run: &sharedModel.AgentRun{Status: sharedModel.AgentRunStatusRunning}}, false},
		"database is out": {runAnswer{err: errs.New(errs.CodeInternalError, "no connection")}, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx, end := context.WithTimeout(context.Background(), 3*time.Second)
			defer end()
			ctx, cancel := context.WithCancel(ctx)
			defer cancel()
			(&AgentService{runs: c.answer}).watchRun(ctx, runKey{}, cancel)
			if c.stops {
				require.ErrorIs(t, ctx.Err(), context.Canceled)
			} else {
				require.ErrorIs(t, ctx.Err(), context.DeadlineExceeded)
			}
		})
	}
}
