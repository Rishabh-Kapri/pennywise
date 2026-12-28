package postgres

import (
	"context"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type cipherPredictionRepo struct {
	cipherPredictionStore
	cipherLearning
}

type cipherPredictionStore struct {
	BaseRepository
}

func NewCipherPredictionRepository(pool *pgxpool.Pool) repository.CipherPredictionRepository {
	base := NewBaseRepository(pool)
	return &cipherPredictionRepo{cipherPredictionStore{base}, cipherLearning{base}}
}

const cipherPredictionColumns = `
	id, budget_id, transaction_id, email_text, llm_reasoning, metadata, amount,
	extracted_account, extracted_payee,
	predicted_payee_id, predicted_category_id,
	account_confidence, payee_confidence, category_confidence,
	source, has_user_corrected,
	actual_payee_id, actual_category_id,
	learned_at, learn_error,
	created_at, updated_at, deleted`

func (r *cipherPredictionStore) Create(
	ctx context.Context,
	p model.CipherPredictionRecord,
) (*model.CipherPredictionRecord, error) {
	now := time.Now()
	return queryOne(ctx, r, byName[model.CipherPredictionRecord], `
		INSERT INTO cipher_predictions (
			budget_id, transaction_id, email_text, llm_reasoning, metadata, amount,
			extracted_account, extracted_payee, predicted_payee_id, predicted_category_id,
			account_confidence, payee_confidence, category_confidence, source,
			has_user_corrected, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,FALSE,$15,$15)
		RETURNING `+cipherPredictionColumns,
		p.BudgetID, p.TransactionID, p.EmailText, p.LLMReasoning, p.Metadata, p.Amount,
		p.ExtractedAccount, p.ExtractedPayee, p.PredictedPayeeID, p.PredictedCategoryID,
		p.AccountConfidence, p.PayeeConfidence, p.CategoryConfidence, p.Source, now)
}

func (r *cipherPredictionStore) GetAll(
	ctx context.Context,
	budgetID uuid.UUID,
) ([]model.CipherPredictionRecord, error) {
	return queryAll(ctx, r, byName[model.CipherPredictionRecord], `
		SELECT `+cipherPredictionColumns+`
		FROM cipher_predictions
		WHERE budget_id = $1 AND deleted = FALSE
		ORDER BY created_at DESC`, budgetID)
}

func (r *cipherPredictionStore) GetByTransactionID(
	ctx context.Context,
	budgetID uuid.UUID,
	txnID uuid.UUID,
) (*model.CipherPredictionRecord, error) {
	return queryOne(ctx, r, byName[model.CipherPredictionRecord], `
		SELECT `+cipherPredictionColumns+`
		FROM cipher_predictions
		WHERE budget_id = $1 AND transaction_id = $2 AND deleted = FALSE`, budgetID, txnID)
}

// MarkReviewed implements [repository.CipherPredictionRepository].
func (r *cipherPredictionStore) MarkReviewed(ctx context.Context, budgetID, txnID uuid.UUID) error {
	return r.exec(ctx, `
		UPDATE cipher_predictions
		SET reviewed_at = NOW(), updated_at = NOW()
		WHERE budget_id = $1 AND transaction_id = $2 AND deleted = FALSE AND reviewed_at IS NULL`, budgetID, txnID)
}

// DeleteByTransactionID implements [repository.CipherPredictionRepository].
func (r *cipherPredictionStore) DeleteByTransactionID(ctx context.Context, budgetID, txnID uuid.UUID) error {
	return r.exec(ctx, `
		UPDATE cipher_predictions
		SET deleted = TRUE, updated_at = NOW()
		WHERE budget_id = $1 AND transaction_id = $2 AND deleted = FALSE`, budgetID, txnID)
}
