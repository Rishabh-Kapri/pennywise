package service

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// demoModelSlug is the free chat model the demo user is given.
const demoModelSlug = "openrouter/free"

// DemoAIConfig gives the demo user a shared key to chat with. Without an
// APIKey the demo has no AI.
type DemoAIConfig struct {
	Providers repository.UserLLMProviderRepository
	Models    repository.UserLLMModelRepository
	Box       *utils.SecretBox
	APIKey    string
}

func (d DemoAIConfig) ensure(ctx context.Context, userID uuid.UUID) error {
	key := strings.TrimSpace(d.APIKey)
	if key == "" {
		return nil
	}
	if d.Providers == nil || d.Models == nil || d.Box == nil {
		return errors.New("demo AI configuration is incomplete")
	}

	sealed, err := d.Box.Seal(key)
	if err != nil {
		return err
	}
	if _, err := d.Providers.Upsert(ctx, userID, repository.UserLLMProviderUpsert{
		Provider:        model.LLMProviderOpenRouter,
		APIKeyEncrypted: sealed,
		APIKeyHint:      keyHint(key),
		Enabled:         true,
	}); err != nil {
		return err
	}

	existing, err := d.findModel(ctx, userID)
	if err != nil {
		return err
	}
	if existing != nil {
		if !existing.IsDefault {
			_, err = d.Models.SetDefault(ctx, userID, existing.ID)
		}
		return err
	}
	_, err = d.Models.Create(ctx, userID, repository.UserLLMModelCreate{
		Provider:    model.LLMProviderOpenRouter,
		Kind:        model.LLMModelChat,
		Slug:        demoModelSlug,
		MakeDefault: true,
		VerifiedAt:  true,
	})
	if !errors.Is(err, repository.ErrLLMModelExists) {
		return err
	}
	// A concurrent login made it first.
	existing, findErr := d.findModel(ctx, userID)
	if findErr != nil || existing == nil {
		return findErr
	}
	_, err = d.Models.SetDefault(ctx, userID, existing.ID)
	return err
}

// findModel returns the demo's model among the user's, or nil.
func (d DemoAIConfig) findModel(ctx context.Context, userID uuid.UUID) (*model.UserLLMModel, error) {
	models, err := d.Models.ListByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	for i, m := range models {
		if m.Provider == model.LLMProviderOpenRouter && m.Kind == model.LLMModelChat && m.Slug == demoModelSlug {
			return &models[i], nil
		}
	}
	return nil, nil
}
