package service

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

type EmbeddingService interface {
	Get(ctx context.Context, docType string, queryStr string, limit int64) ([]model.Embedding, error)
	Create(ctx context.Context, data model.Embedding) error
}

type embeddingService struct {
	repo repository.EmbeddingRepository
}

func NewEmbeddingService(r repository.EmbeddingRepository) EmbeddingService {
	return &embeddingService{repo: r}
}

func (s *embeddingService) Get(
	ctx context.Context,
	docType string,
	queryStr string,
	limit int64,
) ([]model.Embedding, error) {
	return nil, nil
}

func (s *embeddingService) Create(ctx context.Context, data model.Embedding) error {
	return nil
}
