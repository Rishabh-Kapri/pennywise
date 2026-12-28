package postgres

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/jackc/pgx/v5/pgxpool"
)

type embeddingRepository struct {
	BaseRepository
}

func NewEmbeddingRepository(pool *pgxpool.Pool) repository.EmbeddingRepository {
	return &embeddingRepository{BaseRepository: NewBaseRepository(pool)}
}

func (er *embeddingRepository) Get(ctx context.Context, docType string, embedding []float64, limit int64) ([]model.Embedding, error) {
	return queryAll(ctx, er, byName[model.Embedding], `
			SELECT
				content,
				doc_type,
				source_id,
				sequence_index,
				email,
				created_at,
				updated_at,
		    1 - (embedding <=> $2) AS similarity_score
			FROM embeddings
			WHERE doc_type = $1
			ORDER BY embedding <=> $2 ASC
			LIMIT $3;
		`, docType, model.FormatVector(embedding), limit)
}

func (er *embeddingRepository) Create(ctx context.Context, data model.Embedding, embedding []float64) error {
	return er.exec(ctx, `
	  INSERT INTO embeddings (
		  content,
		  doc_type,
		  embedding,
		  source_id,
		  sequence_index,
		  email,
		  created_at,
		  updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, NOW(), NOW())
	`, data.Content, data.DocType, model.FormatVector(embedding), data.SourceID, data.SequenceIndex, data.Email)
}
