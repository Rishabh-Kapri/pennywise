package service

import (
	"context"
	"slices"
	"testing"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type savedModels []sharedModel.UserLLMModel

func (m savedModels) ListUsableForBudget(context.Context, uuid.UUID, ...sharedModel.LLMModelKind) ([]sharedModel.UserLLMModel, error) {
	return slices.Clone(m), nil
}

func TestChooseModel(t *testing.T) {
	ctx := utils.WithUserID(utils.WithBudgetID(context.Background(), uuid.New()), uuid.New())
	off := sharedModel.LLMPrivacy{sharedModel.LLMPrivacyAssistant: {Mode: sharedModel.LLMPrivacyOff}}
	runs := AgentRuns{Models: savedModels{
		{Provider: sharedModel.LLMProviderOpenAI, Slug: "kept-off", IsDefault: true, Privacy: off},
		{Provider: sharedModel.LLMProviderOllama, Slug: "gemma4:12b", LLMModelLimits: sharedModel.LLMModelLimits{MaxOutputTokens: new(900)}},
		{Provider: sharedModel.LLMProviderOpenRouter, Slug: "anthropic/claude-haiku-4.5"},
	}}

	models, err := runs.ChatModels(ctx)
	require.NoError(t, err)
	require.Equal(t, []sharedModel.AgentModel{
		{Provider: "ollama", Name: "gemma4:12b"}, {Provider: "openrouter", Name: "anthropic/claude-haiku-4.5"},
	}, models)

	var req sharedModel.AgentRunCreateRequest
	require.NoError(t, runs.chooseModel(ctx, &req))
	require.Equal(t, "ollama/gemma4:12b", modelLabel(req), "none asked for: the first the assistant may use")
	require.Equal(t, 900, *req.MaxTokens, "the limit its owner set")

	req = sharedModel.AgentRunCreateRequest{ModelProvider: new("openrouter"), ModelName: new("anthropic/claude-haiku-4.5")}
	require.NoError(t, runs.chooseModel(ctx, &req))
	require.Nil(t, req.MaxTokens, "no limit unless one is set")

	for _, name := range [][2]string{{"openai", "kept-off"}, {"anthropic", "claude-sonnet-4-6"}, {"openrouter", "gemma4:12b"}} {
		req = sharedModel.AgentRunCreateRequest{ModelProvider: &name[0], ModelName: &name[1]}
		require.True(t, hasAgentErrorCode(runs.chooseModel(ctx, &req), errs.CodeInvalidArgument), name)
	}
	require.ErrorContains(t, AgentRuns{Models: savedModels{}}.chooseModel(ctx, &sharedModel.AgentRunCreateRequest{}), "No model is set up")
}
