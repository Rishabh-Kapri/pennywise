package service

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

type deletedChat struct {
	repository.AgentRepository
	runs    []sharedModel.AgentRun
	err     error
	stopped []uuid.UUID
}

func (c *deletedChat) GetAllConversationRuns(context.Context, uuid.UUID) ([]sharedModel.AgentRun, error) {
	return c.runs, nil
}

func (c *deletedChat) DeleteConversation(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) error {
	return c.err
}

func (c *deletedChat) Stop(_ context.Context, id uuid.UUID) error {
	c.stopped = append(c.stopped, id)
	return nil
}

func TestDeletingAChatStopsItsAnswer(t *testing.T) {
	running := uuid.New()
	chat := &deletedChat{runs: []sharedModel.AgentRun{
		{ID: uuid.New(), Status: sharedModel.AgentRunStatusCompleted}, {ID: running, Status: sharedModel.AgentRunStatusRunning},
	}}
	s := AgentConversations{Repo: chat, Tx: fakeDBTxn{}, Stops: chat}
	ctx := utils.WithUserID(utils.WithBudgetID(context.Background(), uuid.New()), uuid.New())
	require.NoError(t, s.DeleteConversation(ctx, uuid.New()))
	require.Equal(t, []uuid.UUID{running}, chat.stopped)

	chat.stopped, chat.err = nil, errors.New("not yours")
	require.Error(t, s.DeleteConversation(ctx, uuid.New()))
	require.Empty(t, chat.stopped, "nothing is stopped for a chat that wasn't deleted")
}
