package pubsub

import (
	"context"
	"errors"
	"go.temporal.io/api/serviceerror"
	tc "go.temporal.io/sdk/client"
	"testing"
)

type retryClient struct {
	tc.Client
	ids []string
}

func (c *retryClient) ExecuteWorkflow(_ context.Context, o tc.StartWorkflowOptions, _ interface{}, _ ...interface{}) (tc.WorkflowRun, error) {
	c.ids = append(c.ids, o.ID)
	if len(c.ids) == 1 {
		return nil, errors.New("offline")
	}
	return nil, &serviceerror.WorkflowExecutionAlreadyStarted{}
}
func TestPushRetriesFailedStart(t *testing.T) {
	client := &retryClient{}
	p := EventProcessor{temporalClient: client}
	data := []byte(`{"emailAddress":"a@example.com","historyId":23}`)
	if p.handle(context.Background(), data) {
		t.Fatal("acked failed start")
	}
	if !p.handle(context.Background(), data) || len(client.ids) != 2 || client.ids[0] != client.ids[1] {
		t.Fatal("redelivery did not reach Temporal with the same ID")
	}
}
