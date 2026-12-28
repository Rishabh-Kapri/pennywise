package service

import (
	"context"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/client"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// EmbedderResolver gets a client for one of the user's embedding models.
type EmbedderResolver interface {
	ResolveEmbedder(m sharedModel.UserLLMModel) (client.Embedder, error)
}

// BudgetEmbedder embeds text with the budget owner's embedding model.
type BudgetEmbedder struct {
	Models  repository.UserLLMModelRepository
	Clients EmbedderResolver
	// CallTimeout bounds each call (CIPHER_LLM_CALL_TIMEOUT).
	CallTimeout time.Duration
}

// embed generates an embedding with the budget owner's default embedding model.
// There is no fallback to their other models: stored vectors are only comparable
// to ones from the same model. It returns the model so callers can record it.
func (e *BudgetEmbedder) embed(ctx context.Context, text string) ([]float64, sharedModel.UserLLMModel, error) {
	var none sharedModel.UserLLMModel
	budgetID, err := utils.BudgetIDFromContext(ctx)
	if err != nil {
		return nil, none, err
	}
	models, err := e.Models.ListUsableForBudget(ctx, budgetID, sharedModel.LLMModelEmbedding)
	if err != nil {
		return nil, none, errs.Wrap(errs.CodeInternalError, "loading embedding models", err)
	}
	if len(models) == 0 || !models[0].IsDefault {
		return nil, none, errs.New(errs.CodeAIProviderNotConfigured, "no embedding model set up; add one in Settings → AI")
	}
	m := models[0]

	embedder, err := e.Clients.ResolveEmbedder(m)
	if err != nil {
		return nil, none, err
	}

	embedCtx, cancel := context.WithTimeout(ctx, e.CallTimeout)
	defer cancel()
	embedding, err := embedder.Embed(embedCtx, m.Slug, text)
	if err != nil {
		return nil, none, err
	}
	return embedding, m, nil
}
