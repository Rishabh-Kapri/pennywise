package memory

import (
	"context"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/client"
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
	embedder, err := e.Clients.ResolveEmbedder(models[0])
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, e.Timeout)
	defer cancel()
	values, err := embedder.Embed(ctx, models[0].Slug, text)
	if err != nil {
		return nil, err
	}
	return &model.MemoryVector{Model: models[0].Slug, Values: values}, nil
}
