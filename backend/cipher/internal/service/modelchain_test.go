package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/llm"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/userllm"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/otelSDK"
)

// fakeLLM answers with replyText, or fails with err when err is non-nil.
type fakeLLM struct {
	replyText string
	err       error
	// gotModel and gotMaxTokens record the last request it received.
	gotModel     string
	gotMaxTokens int
	calls        int
}

func (f *fakeLLM) Chat(
	ctx context.Context,
	req sharedModel.ChatRequest,
	_ *string,
) (*sharedModel.ChatResponse, error) {
	f.calls++
	f.gotModel = req.Model
	f.gotMaxTokens = req.MaxTokens
	if f.err != nil {
		return nil, f.err
	}
	return &sharedModel.ChatResponse{
		Model: req.Model,
		Message: sharedModel.AgentMessage{
			Content: []sharedModel.ContentBlock{{Type: "text", Text: f.replyText}},
		},
	}, nil
}

func (f *fakeLLM) Stream(ctx context.Context, req sharedModel.ChatRequest, _ *string) <-chan sharedModel.StreamChunk {
	ch := make(chan sharedModel.StreamChunk)
	close(ch)
	return ch
}

// fakeResolver maps provider names to fake clients. Providers absent from the
// map resolve with an error, standing in for a missing API key.
type fakeResolver struct {
	clients   map[string]*fakeLLM
	models    map[string]string
	targets   []llm.Target
	telemetry otelSDK.TelemetryProvider
}

func (r *fakeResolver) Targets(context.Context) ([]llm.Target, error) {
	return r.targets, nil
}

func (r *fakeResolver) Resolve(_ context.Context, provider, model string) (*llm.ObservedLLM, string, error) {
	client, ok := r.clients[provider]
	if !ok {
		return nil, "", errors.New("provider not configured: " + provider)
	}
	if model == "" {
		model = r.models[provider]
	}
	return llm.NewObservedLLM(client, r.telemetry, "test"), model, nil
}

func newTestTelemetry(t *testing.T) otelSDK.TelemetryProvider {
	t.Helper()
	// Disabled like the agent tests: the full SDK can deadlock in its own
	// error handler (otel error -> log bridge -> otel error).
	tel, err := otelSDK.NewTelemetry(context.Background(), otelSDK.Config{
		ServiceName:     "cipher-test",
		OtelSdkDisabled: true,
	})
	require.NoError(t, err)
	return tel
}

func TestChatWithFallback(t *testing.T) {
	const reply = `{"ok":true}`
	down := errors.New("status code: 530: error code: 1033")
	ollama := llm.Target{Provider: "ollama", Model: "gemma4:12b"}
	openrouter := llm.Target{Provider: "openrouter", Model: "google/gemini-2.5-flash"}
	// received is what a provider was last sent, and how often it was called.
	type received struct {
		calls     int
		model     string
		maxTokens int
	}

	tests := []struct {
		name      string
		targets   []llm.Target
		clients   map[string]*fakeLLM // a target without one is not configured
		maxTokens int
		want      map[string]received
		wantErr   bool
	}{
		{
			name:    "the first healthy provider answers alone",
			targets: []llm.Target{ollama, openrouter},
			clients: map[string]*fakeLLM{"ollama": {replyText: reply}, "openrouter": {replyText: `{"ok":false}`}},
			want:    map[string]received{"ollama": {calls: 1, model: "gemma4:12b"}, "openrouter": {}},
		},
		{
			name:    "the next provider serves when the first is down",
			targets: []llm.Target{ollama, openrouter},
			clients: map[string]*fakeLLM{"ollama": {err: down}, "openrouter": {replyText: reply}},
			want: map[string]received{
				"ollama":     {calls: 1, model: "gemma4:12b"},
				"openrouter": {calls: 1, model: "google/gemini-2.5-flash"},
			},
		},
		{
			// An empty target model falls back to the provider's registry default.
			name:    "an unconfigured provider is skipped",
			targets: []llm.Target{{Provider: "anthropic"}, {Provider: "openrouter"}},
			clients: map[string]*fakeLLM{"openrouter": {replyText: reply}},
			want:    map[string]received{"openrouter": {calls: 1, model: "gemini"}},
		},
		{
			name:    "every provider failing is an error",
			targets: []llm.Target{{Provider: "ollama"}, {Provider: "openrouter"}},
			clients: map[string]*fakeLLM{
				"ollama":     {err: errors.New("connection refused")},
				"openrouter": {err: errors.New("429 rate limited")},
			},
			want: map[string]received{
				"ollama":     {calls: 1, model: "gemma4"},
				"openrouter": {calls: 1, model: "gemini"},
			},
			wantErr: true,
		},
		{
			// Ollama maps the cap to num_predict, a free generation ceiling.
			name:      "a local model keeps the caller's token budget",
			targets:   []llm.Target{ollama},
			clients:   map[string]*fakeLLM{"ollama": {replyText: reply}},
			maxTokens: 100000,
			want:      map[string]received{"ollama": {calls: 1, model: "gemma4:12b", maxTokens: 100000}},
		},
		{
			// Hosted APIs validate the cap against the model's own limit.
			name:      "only the hosted model's token budget is capped",
			targets:   []llm.Target{ollama, openrouter},
			clients:   map[string]*fakeLLM{"ollama": {err: down}, "openrouter": {replyText: reply}},
			maxTokens: 100000,
			want: map[string]received{
				"ollama":     {calls: 1, model: "gemma4:12b", maxTokens: 100000},
				"openrouter": {calls: 1, model: "google/gemini-2.5-flash", maxTokens: cloudMaxOutputTokens},
			},
		},
		{
			name:      "a budget under the cap is left alone",
			targets:   []llm.Target{openrouter},
			clients:   map[string]*fakeLLM{"openrouter": {replyText: reply}},
			maxTokens: 256,
			want:      map[string]received{"openrouter": {calls: 1, model: "google/gemini-2.5-flash", maxTokens: 256}},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			chain := &ModelChain{CallTimeout: time.Minute, Resolver: &fakeResolver{
				clients:   tc.clients,
				models:    map[string]string{"ollama": "gemma4", "openrouter": "gemini"},
				targets:   tc.targets,
				telemetry: newTestTelemetry(t),
			}}

			res, err := chain.chat(context.Background(), "parse:extract", sharedModel.ChatRequest{
				MaxTokens: tc.maxTokens,
				Messages:  llm.Prompt("", "hello"),
			})

			if tc.wantErr {
				require.ErrorContains(t, err, "parse:extract")
			} else {
				require.NoError(t, err)
				require.Equal(t, reply, res.Message.Content[0].Text)
			}
			for provider, want := range tc.want {
				got := tc.clients[provider]
				require.Equal(t, want, received{got.calls, got.gotModel, got.gotMaxTokens}, provider)
			}
		})
	}
}

// A misconfigured chain must not silently do nothing.
func TestChatWithFallbackErrorsWithoutTargets(t *testing.T) {
	chain := &ModelChain{Resolver: &fakeResolver{}}

	_, err := chain.chat(context.Background(), "parse:extract", sharedModel.ChatRequest{})

	require.ErrorIs(t, err, userllm.ErrNotConfigured)
}
