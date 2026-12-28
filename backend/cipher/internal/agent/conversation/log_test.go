package conversation

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/llm"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/otelSDK"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/privacy"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type observationRepo struct {
	repository.AgentMemoryRepository
	saved model.AgentObservationalMemory
}

func (*observationRepo) GetLastObservedSequence(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (int, error) {
	return 0, nil
}

func (r *observationRepo) CreateObservationalMemory(_ context.Context, data model.AgentObservationalMemory) (*model.AgentObservationalMemory, error) {
	r.saved = data
	return &data, nil
}

type observer struct{ llm.LLM }

func (observer) Chat(_ context.Context, req model.ChatRequest, _ *string) (*model.ChatResponse, error) {
	if req.Provider != "ollama" || req.Model != "local" {
		return nil, errors.New("the memory must be written by the chat's own model")
	}
	return &model.ChatResponse{
		Message: textMessage(model.RoleAssistant, 1, `{"observations":[{"text":"synthetic-private-observation"}]}`),
		Usage:   model.Usage{OutputTokens: 15},
	}, nil
}

func TestObservationLogExcludesContent(t *testing.T) {
	ctx := context.Background()
	tel, err := otelSDK.NewTelemetry(ctx, otelSDK.Config{ServiceName: "test", OtelSdkDisabled: true})
	require.NoError(t, err)
	var logs bytes.Buffer
	original := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	defer slog.SetDefault(original)
	repo := &observationRepo{}
	resolver := llm.NewLLMRegistry(map[string]llm.RegistryEntry{
		"ollama": {Client: llm.NewObservedLLM(observer{}, tel, "test")},
	}, []string{"ollama"})
	m := NewObserver(repo, resolver, time.UTC)
	m.countTokens = func([]model.AgentMessage) (int, error) { return 8000, nil }
	require.NoError(t, m.OnRunPersisted(ctx, AgentRunData{Provider: "ollama", Model: "local", Messages: []model.AgentMessage{
		textMessage(model.RoleUser, 1, "synthetic-private-question"),
	}}))
	require.Len(t, repo.saved.Observations, 1)
	require.Equal(t, "synthetic-private-observation", repo.saved.Observations[0].Text)
	require.Contains(t, logs.String(), `"outputTokens":15`)
	require.NotContains(t, logs.String(), "synthetic-private")
}

func TestObserverSkipsPurchaseChatsWhenModelCannotReadReceipts(t *testing.T) {
	ctx := context.Background()
	tel, err := otelSDK.NewTelemetry(ctx, otelSDK.Config{ServiceName: "test", OtelSdkDisabled: true})
	require.NoError(t, err)
	repo := &observationRepo{}
	resolver := llm.NewLLMRegistry(map[string]llm.RegistryEntry{
		"ollama": {Client: llm.NewObservedLLM(observer{}, tel, "test")},
	}, []string{"ollama"})
	m := NewObserver(repo, resolver, time.UTC)
	m.countTokens = func([]model.AgentMessage) (int, error) { return 8000, nil }
	require.NoError(t, m.OnRunPersisted(ctx, AgentRunData{Provider: "ollama", Model: "local", Messages: []model.AgentMessage{
		textMessage(model.RoleUser, 1, "What did I buy?"),
		{Role: model.RoleAssistant, Sequence: 2, ToolCalls: []model.ToolCall{{Name: privacy.PurchasesTool}}},
		textMessage(model.RoleAssistant, 3, "synthetic-private-receipt"),
	}}))
	require.Empty(t, repo.saved.Observations)
}
