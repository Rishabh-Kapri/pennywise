package providers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/handler"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/llm"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/transport"

	"github.com/stretchr/testify/require"
)

// fakeTransport answers every request with body, or streams events, and keeps
// the last request.
type fakeTransport struct {
	body   []byte
	events []transport.SSEEvent
	req    *transport.Request
}

func (t *fakeTransport) Send(_ context.Context, req *transport.Request) (transport.Response, error) {
	t.req = req
	return transport.Response{StatusCode: http.StatusOK, Body: t.body}, nil
}

func (t *fakeTransport) Stream(ctx context.Context, req *transport.Request) (transport.StreamResponse, error) {
	t.req = req
	events := make(chan transport.SSEEvent)
	go func() {
		defer close(events)
		for _, event := range t.events {
			select {
			case events <- event:
			case <-ctx.Done():
				return
			}
		}
	}()
	return transport.StreamResponse{StatusCode: http.StatusOK, Events: events}, nil
}

func userSays(model, text string) sharedModel.ChatRequest {
	return sharedModel.ChatRequest{
		Model:    model,
		Messages: []sharedModel.AgentMessage{llm.TextMessage(sharedModel.RoleUser, text)},
	}
}

// streamAll runs one streamed call to its end.
func streamAll(client llm.LLM, req sharedModel.ChatRequest) sharedModel.StepResult {
	ctx := context.Background()
	return handler.ProcessStream(ctx, &req, client.Stream(ctx, req, nil), handler.StreamHandler{})
}

// newTestLumo is a Lumo client whose server decodes each request for answer.
func newTestLumo(t *testing.T, answer func(w http.ResponseWriter, req openAIReq)) llm.LLM {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req openAIReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		answer(w, req)
	}))
	t.Cleanup(server.Close)
	client, err := NewLumoClient(server.URL, "", nil)
	require.NoError(t, err)
	return client
}
