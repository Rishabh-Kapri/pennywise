package pipeline

import (
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestChoiceOf(t *testing.T) {
	step := Step{ID: "check", Label: "Check", DefaultAdapter: "decisions", Adapters: []Adapter{
		{ID: "decisions", UsesModel: true, ModelKind: model.LLMModelDecision}, {ID: "llm", UsesModel: true, ModelKind: model.LLMModelChat}, {ID: "regex"},
	}}
	mine := func(kind model.LLMModelKind) model.UserLLMModel {
		return model.UserLLMModel{ID: uuid.New(), Kind: kind, Provider: model.LLMProviderOllama, Slug: string(kind)}
	}
	chat, decision, embedding := mine(model.LLMModelChat), mine(model.LLMModelDecision), mine(model.LLMModelEmbedding)
	all := []model.UserLLMModel{chat, decision, embedding}

	got, err := ChoiceOf(step, "", chat.ID, all)
	require.NoError(t, err)
	require.Equal(t, model.MessageStepChoice{Step: "check", Adapter: "llm", ModelID: &chat.ID}, *got, "the default way needs another kind of model")
	got, err = ChoiceOf(step, "", decision.ID, all)
	require.NoError(t, err)
	require.Equal(t, "decisions", got.Adapter)
	_, err = ChoiceOf(step, "llm", decision.ID, all)
	require.ErrorContains(t, err, "can't run with")
	_, err = ChoiceOf(step, "", embedding.ID, all)
	require.ErrorContains(t, err, "can't run with")
	_, err = ChoiceOf(step, "", uuid.New(), all)
	require.ErrorContains(t, err, "isn't set up")

	// Nothing runs a step its privacy settings keep from it.
	chat.Privacy = model.LLMPrivacy{model.LLMPrivacyMessages: {Mode: model.LLMPrivacyOff}}
	_, err = ChoiceOf(step, "", chat.ID, []model.UserLLMModel{chat})
	require.ErrorContains(t, err, "privacy settings")
}
