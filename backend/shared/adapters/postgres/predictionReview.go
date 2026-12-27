package postgres

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type predictionReviewRepo struct {
	BaseRepository
}

func NewPredictionReviewRepository(pool *pgxpool.Pool) repository.PredictionReviewRepository {
	return &predictionReviewRepo{BaseRepository: NewBaseRepository(pool)}
}

const predictionReviewSelect = `
	SELECT
		cp.id, cp.budget_id, cp.transaction_id, cp.email_text, cp.llm_reasoning, cp.metadata, cp.amount,
		cp.extracted_account, cp.extracted_payee,
		cp.predicted_payee_id, cp.predicted_category_id,
		cp.account_confidence, cp.payee_confidence, cp.category_confidence,
		cp.source, cp.has_user_corrected,
		cp.actual_payee_id, cp.actual_category_id, cp.reviewed_at,
		cp.created_at, cp.updated_at, cp.deleted,
		t.date AS transaction_date, t.amount AS transaction_amount, COALESCE(t.note, '') AS transaction_note,
		a.name AS account_name,
		t.payee_id AS current_payee_id, cur_p.name AS current_payee_name,
		t.category_id AS current_category_id, cur_c.name AS current_category_name,
		pred_p.name AS predicted_payee_name, pred_c.name AS predicted_category_name
	FROM cipher_predictions cp
	JOIN transactions t ON t.id = cp.transaction_id AND t.deleted = FALSE
	LEFT JOIN accounts a ON a.id = t.account_id
	LEFT JOIN payees cur_p ON cur_p.id = t.payee_id
	LEFT JOIN categories cur_c ON cur_c.id = t.category_id
	LEFT JOIN payees pred_p ON pred_p.id = cp.predicted_payee_id
	LEFT JOIN categories pred_c ON pred_c.id = cp.predicted_category_id
`

func (r *predictionReviewRepo) GetQueue(
	ctx context.Context,
	budgetID uuid.UUID,
	includeReviewed bool,
	limit int,
) ([]model.PredictionReviewItem, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}

	query := predictionReviewSelect + ` WHERE cp.budget_id = $1 AND cp.deleted = FALSE`
	if !includeReviewed {
		query += ` AND cp.reviewed_at IS NULL`
	}
	// least-confident first: those are the ones worth a human's attention
	query += `
		ORDER BY LEAST(
			COALESCE(cp.payee_confidence, 1),
			COALESCE(cp.category_confidence, 1)
		) ASC, cp.created_at DESC
		LIMIT $2`

	return queryList(ctx, r, byName[model.PredictionReviewItem], query, budgetID, limit)
}

func (r *predictionReviewRepo) GetByID(
	ctx context.Context,
	budgetID uuid.UUID,
	id uuid.UUID,
) (*model.PredictionReviewItem, error) {
	return queryOne(ctx, r, byName[model.PredictionReviewItem],
		predictionReviewSelect+` WHERE cp.budget_id = $1 AND cp.id = $2 AND cp.deleted = FALSE`, budgetID, id)
}

func (r *predictionReviewRepo) MarkReviewed(
	ctx context.Context,
	budgetID uuid.UUID,
	id uuid.UUID,
	actualPayeeID *uuid.UUID,
	actualCategoryID *uuid.UUID,
) error {
	return r.execOne(ctx, errNoRows, `UPDATE cipher_predictions
		 SET reviewed_at = NOW(),
		     actual_payee_id = COALESCE($1, actual_payee_id),
		     actual_category_id = COALESCE($2, actual_category_id),
		     updated_at = NOW()
		 WHERE budget_id = $3 AND id = $4 AND deleted = FALSE`, actualPayeeID, actualCategoryID, budgetID, id)
}
