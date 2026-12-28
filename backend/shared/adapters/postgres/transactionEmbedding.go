package postgres

import (
	"context"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type transactionEmbeddingRepository struct {
	BaseRepository
}

func NewTransactionEmbeddingRepository(pool *pgxpool.Pool) repository.TransactionEmbeddingRepository {
	return &transactionEmbeddingRepository{BaseRepository: NewBaseRepository(pool)}
}

func (r *transactionEmbeddingRepository) SearchSimilar(ctx context.Context, budgetID uuid.UUID, amount float64, embedding []float64, limit int) ([]model.TransactionEmbedding, error) {
	results, err := queryAll(ctx, r, byName[model.TransactionEmbedding], `
			SELECT
				id,
				budget_id,
				embedding_text,
				payee_id,
				category_id,
				amount,
				source,
		    (embedding <=> $1) AS vector_distance,
		    -- Added NULLIF to handle zero amounts
        ABS(ABS(amount) - ABS($4)) / NULLIF(GREATEST(ABS(amount), ABS($4)), 0) AS amount_penalty,
				created_at,
				updated_at
			FROM transaction_embeddings
			WHERE budget_id = $2
			  -- a deleted payee's examples would win matches that then fail
			  AND (payee_id IS NULL OR EXISTS (
			    SELECT 1 FROM payees p WHERE p.id = transaction_embeddings.payee_id AND p.deleted = FALSE))
			ORDER BY 
        (embedding <=> $1) +
        (COALESCE(ABS(ABS(amount) - ABS($4)) / NULLIF(GREATEST(ABS(amount), ABS($4)), 0), 0) * 0.15) ASC
			LIMIT $3
		`, model.FormatVector(embedding), budgetID, limit, amount)
	if err != nil {
		return nil, errs.Wrap(errs.CodeInternalError, "SearchSimilar", err)
	}
	return results, nil
}

func (r *transactionEmbeddingRepository) Upsert(ctx context.Context, data model.TransactionEmbedding, embedding []float64) error {
	return r.exec(ctx, `
	  INSERT INTO transaction_embeddings (
	    budget_id, embedding_text, embedding, payee_id, category_id, amount, source
	  ) VALUES ($1, $2, $3, $4, $5, $6, $7)
	  ON CONFLICT (budget_id, embedding_text) 
	  DO UPDATE SET
      -- Keep a rolling average of the typical spend amount
	    AMOUNT = (EXCLUDED.AMOUNT + transaction_embeddings.amount) / 2,
	    -- if the user changed the payee and category, update it
	    category_id = EXCLUDED.category_id,
	    payee_id = EXCLUDED.payee_id,
	    updated_at = NOW()
	`,
		data.BudgetID, data.EmbeddingText, model.FormatVector(embedding),
		data.PayeeID, data.CategoryID, data.Amount, data.Source)
}
