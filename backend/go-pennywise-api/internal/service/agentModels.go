package service

import (
	"context"
	"slices"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
)

type usableModels interface {
	ListUsableForBudget(ctx context.Context, budgetID uuid.UUID, kinds ...sharedModel.LLMModelKind) ([]sharedModel.UserLLMModel, error)
}

// ChatModels are the models the budget's owner lets the assistant use, their
// default first. Members see their names only, as they can't open the owner's
// AI settings.
func (s AgentRuns) ChatModels(ctx context.Context) ([]sharedModel.AgentModel, error) {
	allowed, err := s.allowedModels(ctx)
	if err != nil {
		return nil, err
	}
	models := make([]sharedModel.AgentModel, 0, len(allowed))
	for _, m := range allowed {
		models = append(models, sharedModel.AgentModel{Provider: m.Provider, Name: m.Slug, IsDefault: m.IsDefault})
	}
	return models, nil
}

func (s AgentRuns) allowedModels(ctx context.Context) ([]sharedModel.UserLLMModel, error) {
	_, budgetID, err := agentContext(ctx)
	if err != nil {
		return nil, err
	}
	saved, err := s.Models.ListUsableForBudget(ctx, budgetID, sharedModel.LLMModelChat)
	if err != nil {
		return nil, errs.Wrap(errs.CodeInternalError, "loading chat models", err)
	}
	return slices.DeleteFunc(saved, func(m sharedModel.UserLLMModel) bool {
		return m.PrivacyRule(sharedModel.LLMPrivacyAssistant).Mode == sharedModel.LLMPrivacyOff
	}), nil
}

// chooseModel checks that the model asked for is one of ChatModels, or fills in
// the first of them, so a run always says which model answered it. A reply gets
// the model's own token limit, when its owner set one.
func (s AgentRuns) chooseModel(ctx context.Context, req *sharedModel.AgentRunCreateRequest) error {
	models, err := s.allowedModels(ctx)
	if err != nil {
		return err
	}
	if len(models) == 0 {
		return errs.New(errs.CodeInvalidArgument, "No model is set up for the assistant. The budget's owner can add one in Settings → AI.")
	}
	if req.ModelProvider == nil {
		req.ModelProvider, req.ModelName = new(string(models[0].Provider)), &models[0].Slug
	}
	i := slices.IndexFunc(models, func(m sharedModel.UserLLMModel) bool {
		return string(m.Provider) == *req.ModelProvider && m.Slug == *req.ModelName
	})
	if i < 0 {
		return errs.New(errs.CodeInvalidArgument, "%s isn't set up for the assistant. Pick another model.", *req.ModelName)
	}
	if limit := models[i].MaxOutputTokens; limit != nil && (req.MaxTokens == nil || *req.MaxTokens > *limit) {
		req.MaxTokens = limit
	}
	return nil
}
