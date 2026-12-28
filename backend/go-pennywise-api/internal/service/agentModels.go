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
	_, budgetID, err := agentContext(ctx)
	if err != nil {
		return nil, err
	}
	saved, err := s.Models.ListUsableForBudget(ctx, budgetID, sharedModel.LLMModelChat)
	if err != nil {
		return nil, errs.Wrap(errs.CodeInternalError, "loading chat models", err)
	}
	models := make([]sharedModel.AgentModel, 0, len(saved))
	for _, m := range saved {
		if m.PrivacyRule(sharedModel.LLMPrivacyAssistant).Mode != sharedModel.LLMPrivacyOff {
			models = append(models, sharedModel.AgentModel{Provider: m.Provider, Name: m.Slug, IsDefault: m.IsDefault})
		}
	}
	return models, nil
}

// chooseModel checks that the model asked for is one of ChatModels, or fills in
// the first of them, so a run always says which model answered it.
func (s AgentRuns) chooseModel(ctx context.Context, req *sharedModel.AgentRunCreateRequest) error {
	models, err := s.ChatModels(ctx)
	if err != nil {
		return err
	}
	if len(models) == 0 {
		return errs.New(errs.CodeInvalidArgument, "No model is set up for the assistant. The budget's owner can add one in Settings → AI.")
	}
	if req.ModelProvider == nil {
		req.ModelProvider, req.ModelName = new(string(models[0].Provider)), &models[0].Name
		return nil
	}
	if !slices.ContainsFunc(models, func(m sharedModel.AgentModel) bool {
		return string(m.Provider) == *req.ModelProvider && m.Name == *req.ModelName
	}) {
		return errs.New(errs.CodeInvalidArgument, "%s isn't set up for the assistant. Pick another model.", *req.ModelName)
	}
	return nil
}
