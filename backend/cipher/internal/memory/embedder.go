package memory

import (
	"context"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/client"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
)

// OwnerEmbedder embeds with the budget owner's default embedding model. There is
// no fallback to their other models, whose vectors couldn't be compared. Cloud
// models are refused by the resolver.
type OwnerEmbedder struct {
	Models  repository.UserLLMModelRepository
	Clients interface {
		ResolveEmbedder(m model.UserLLMModel) (client.Embedder, error)
	}
	Timeout time.Duration
}

func (e OwnerEmbedder) Embed(ctx context.Context, budgetID uuid.UUID, text string) (*model.MemoryVector, error) {
	models, err := e.Models.ListUsableForBudget(ctx, budgetID, model.LLMModelEmbedding)
	if err != nil || len(models) == 0 || !models[0].IsDefault {
		return nil, err
	}
	return e.embed(ctx, models[0], text)
}

// EmbedWith embeds with any of the owner's embedding models. Its vectors only
// compare with others from the same model, so never save one.
func (e OwnerEmbedder) EmbedWith(ctx context.Context, budgetID, modelID uuid.UUID, text string) (*model.MemoryVector, error) {
	models, err := e.Models.ListUsableForBudget(ctx, budgetID, model.LLMModelEmbedding)
	if err != nil {
		return nil, err
	}
	for _, m := range models {
		if m.ID == modelID {
			return e.embed(ctx, m, text)
		}
	}
	return nil, errs.New(errs.CodeInvalidArgument, "that embedding model isn't set up in Settings → AI")
}

func (e OwnerEmbedder) embed(ctx context.Context, m model.UserLLMModel, text string) (*model.MemoryVector, error) {
	embedder, err := e.Clients.ResolveEmbedder(m)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, e.Timeout)
	defer cancel()
	values, err := embedder.Embed(ctx, m.Slug, text)
	if err != nil {
		return nil, err
	}
	return &model.MemoryVector{Model: m.Slug, Values: values}, nil
}
