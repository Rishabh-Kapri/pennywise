package service

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/transport"
)

type AgentClient struct {
	client *transport.Client
}

func NewCipherAgentClient(client *transport.Client) *AgentClient {
	return &AgentClient{client: client}
}

func (c *AgentClient) CreateRun(
	ctx context.Context,
	req sharedModel.AgentRunCreateRequest,
) (*sharedModel.AgentRun, error) {
	return transport.Post[*sharedModel.AgentRun](ctx, c.client, "/api/agent/runs", nil, req)
}

func (c *AgentClient) CancelRun(ctx context.Context, id uuid.UUID) (*sharedModel.AgentRun, error) {
	return transport.Post[*sharedModel.AgentRun](
		ctx,
		c.client,
		fmt.Sprintf("/api/agent/runs/%s/cancel", id.String()),
		nil,
		nil,
	)
}
