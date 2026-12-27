package postgres

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
)

// cipherLearning tracks which corrected predictions cipher has learned from.
type cipherLearning struct {
	BaseRepository
}

func (r *cipherLearning) MarkUserCorrected(
	ctx context.Context,
	budgetID uuid.UUID,
	txnID uuid.UUID,
	actualPayeeID *uuid.UUID,
	actualCategoryID *uuid.UUID,
) error {
	return r.execOne(ctx, errNoRows, `UPDATE cipher_predictions
		 SET has_user_corrected = TRUE,
		     actual_payee_id = $1,
		     actual_category_id = $2,
		     reviewed_at = COALESCE(reviewed_at, NOW()),
		     updated_at = NOW()
		 WHERE budget_id = $3 AND transaction_id = $4 AND deleted = FALSE`,
		actualPayeeID, actualCategoryID, budgetID, txnID,
	)
}

// MarkLearned records that this prediction has taught the pipeline, clearing any
// error from an earlier failed attempt.
func (r *cipherLearning) MarkLearned(
	ctx context.Context,
	budgetID uuid.UUID,
	txnID uuid.UUID,
) error {
	return r.execOne(ctx, errNoRows, `UPDATE cipher_predictions
		 SET learned_at = NOW(),
		     learn_error = NULL,
		     updated_at = NOW()
		 WHERE budget_id = $1 AND transaction_id = $2 AND deleted = FALSE`, budgetID, txnID)
}

// ClaimLearning implements [repository.CipherPredictionRepository].
func (r *cipherLearning) ClaimLearning(ctx context.Context, budgetID, txnID uuid.UUID) (bool, error) {
	return r.execChanged(ctx, `
		UPDATE cipher_predictions
		SET learned_at = NOW(), learn_error = NULL, updated_at = NOW()
		WHERE budget_id = $1 AND transaction_id = $2 AND deleted = FALSE AND learned_at IS NULL`, budgetID, txnID)
}

// MarkLearnFailed records why learning failed, leaving learned_at NULL so the
// row stays in the backfill's pending set. Runs outside any caller transaction:
// the failure it records is usually the reason that transaction is being rolled
// back.
func (r *cipherLearning) MarkLearnFailed(
	ctx context.Context,
	budgetID uuid.UUID,
	txnID uuid.UUID,
	reason string,
) error {
	return r.exec(ctx, `UPDATE cipher_predictions
		 SET learn_error = $1,
		     updated_at = NOW()
		 WHERE budget_id = $2 AND transaction_id = $3 AND deleted = FALSE`,
		truncateLearnError(reason), budgetID, txnID,
	)
}

// learnErrorMaxLen bounds what is stored: these come from upstream errors that
// can carry a whole response body, and the column is only ever read by a human.
const learnErrorMaxLen = 500

func truncateLearnError(reason string) string {
	if len(reason) <= learnErrorMaxLen {
		return reason
	}
	return reason[:learnErrorMaxLen]
}

// ListPendingLearning returns transactions whose prediction has never been
// learned from, oldest first so a repeated backfill walks forward through
// history instead of re-reading the same page.
//
// Only rows the learning step can actually use are returned: it needs a payee, a
// category and the raw bank text future emails are matched against.
func (r *cipherLearning) ListPendingLearning(
	ctx context.Context,
	budgetID uuid.UUID,
	limit int,
	retryFailed bool,
) ([]model.LearningCandidate, error) {
	if limit <= 0 {
		limit = 1
	}
	return queryAll(ctx, r, byName[model.LearningCandidate], `SELECT t.id AS transaction_id, t.payee_id, t.category_id, t.amount, t.raw_bank_text, cp.learn_error
		 FROM cipher_predictions cp
		 JOIN transactions t ON t.id = cp.transaction_id
		 WHERE cp.budget_id = $1
		   AND cp.deleted = FALSE
		   AND cp.learned_at IS NULL
		   AND ($2 OR cp.learn_error IS NULL)
		   AND t.deleted = FALSE
		   AND t.payee_id IS NOT NULL
		   AND t.category_id IS NOT NULL
		   AND t.category_parts IS NULL
		   AND COALESCE(BTRIM(t.raw_bank_text), '') != ''
		 ORDER BY cp.created_at ASC
		 LIMIT $3`, budgetID, retryFailed, limit)
}

// LearningStats counts how much of the budget's prediction history has taught
// the pipeline. Pending counts only rows a backfill could actually process --
// it applies the same eligibility filter as ListPendingLearning, so a caller can
// loop until Pending reaches zero. Rows that can never be learned from (no
// payee, no category or several, no raw bank text, deleted transaction) are counted as
// Skipped instead, and Total = Learned + Pending + Skipped.
func (r *cipherLearning) LearningStats(
	ctx context.Context,
	budgetID uuid.UUID,
) (model.LearningStats, error) {
	stats, err := queryOne(ctx, r, byName[model.LearningStats], `
		WITH scoped AS (
			SELECT
				cp.learned_at,
				cp.learn_error,
				(
					t.id IS NOT NULL
					AND t.deleted = FALSE
					AND t.payee_id IS NOT NULL
					AND t.category_id IS NOT NULL
					AND t.category_parts IS NULL
					AND COALESCE(BTRIM(t.raw_bank_text), '') != ''
				) AS learnable
			FROM cipher_predictions cp
			LEFT JOIN transactions t ON t.id = cp.transaction_id
			WHERE cp.budget_id = $1 AND cp.deleted = FALSE
		)
		SELECT
			COUNT(*) AS total,
			COUNT(*) FILTER (WHERE learned_at IS NOT NULL) AS learned,
			COUNT(*) FILTER (WHERE learned_at IS NULL AND learnable) AS pending,
			COUNT(*) FILTER (WHERE learned_at IS NULL AND learnable AND learn_error IS NOT NULL) AS failed,
			COUNT(*) FILTER (WHERE learned_at IS NULL AND NOT learnable) AS skipped
		FROM scoped`, budgetID)
	if err != nil {
		return model.LearningStats{}, err
	}
	return *stats, nil
}
