package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type predictionRepo struct {
	BaseRepository
}

const predictionColumns = `
	id, budget_id, transaction_id, email_text, amount, account, account_prediction,
	payee, payee_prediction, category, category_prediction, has_user_corrected,
	user_corrected_account, user_corrected_payee, user_corrected_category, created_at, updated_at`

func NewPredictionRepository(pool *pgxpool.Pool) repository.PredictionRepository {
	return &predictionRepo{BaseRepository: NewBaseRepository(pool)}
}

// @TODO: add support for search query
func (r *predictionRepo) GetAll(ctx context.Context, budgetId uuid.UUID) ([]model.Prediction, error) {
	return queryAll(ctx, r, byName[model.Prediction], `
		 SELECT `+predictionColumns+`
		 FROM predictions
		 WHERE budget_id = $1 AND deleted = FALSE;`, budgetId)
}

func (r *predictionRepo) GetByTxnId(ctx context.Context, budgetId uuid.UUID, txnId uuid.UUID) (*model.Prediction, error) {
	return queryOne(ctx, r, byName[model.Prediction], `
		  SELECT `+predictionColumns+`
		  FROM predictions
		  WHERE budget_id = $1 AND transaction_id = $2 AND deleted = FALSE`, budgetId, txnId)
}

// Create inserts the prediction as not yet corrected by the user.
func (r *predictionRepo) Create(ctx context.Context, prediction model.Prediction) ([]model.Prediction, error) {
	now := time.Now()
	return queryList(ctx, r, byName[model.Prediction], `
		INSERT INTO predictions (
				budget_id, transaction_id, email_text, amount, account, account_prediction,
				payee, payee_prediction, category, category_prediction, has_user_corrected, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, FALSE, $11, $11)
		RETURNING id, budget_id, transaction_id, email_text, amount, account, account_prediction, payee, payee_prediction, category, category_prediction, has_user_corrected, created_at`,
		prediction.BudgetID,
		prediction.TransactionID,
		prediction.EmailText,
		prediction.Amount,
		prediction.Account,
		prediction.AccountPrediction,
		prediction.Payee,
		prediction.PayeePrediction,
		prediction.Category,
		prediction.CategoryPrediction,
		now,
	)
}

// Update modifies an existing Prediction record in the predictions table.
// It updates all fields except for created_at, setting updated_at to the current time.
// Returns any error encountered during the database operation.
// Run it inside repository.DBTxn.Do to make it part of a larger transaction.
func (r *predictionRepo) Update(ctx context.Context, budgetId uuid.UUID, id uuid.UUID, prediction model.Prediction) error {
	return r.execOne(ctx, fmt.Errorf("No active prediction found with the given id: %v", id), `
		  UPDATE predictions SET
				transaction_id = $1,
				email_text = $2,
				amount = $3,
				account = $4,
				account_prediction = $5,
				payee = $6,
				payee_prediction = $7,
				category = $8,
				category_prediction = $9,
				has_user_corrected = $10,
				user_corrected_account = $11,
				user_corrected_payee = $12,
				user_corrected_category = $13,
				updated_at = NOW()
		  WHERE budget_id = $14 AND id = $15`,
		prediction.TransactionID,
		prediction.EmailText,
		prediction.Amount,
		prediction.Account,
		prediction.AccountPrediction,
		prediction.Payee,
		prediction.PayeePrediction,
		prediction.Category,
		prediction.CategoryPrediction,
		prediction.HasUserCorrected,
		prediction.UserCorrectedAccount,
		prediction.UserCorrectedPayee,
		prediction.UserCorrectedCategory,
		budgetId,
		id,
	)
}

// DeleteById marks the prediction entry as deleted (soft delete) with the specified budgetId and id.
func (r *predictionRepo) DeleteByTxnId(ctx context.Context, budgetId uuid.UUID, txnId uuid.UUID) error {
	return r.execOne(ctx, errors.New("No active prediction found with the given id and budgetId"),
		`UPDATE predictions SET deleted = TRUE WHERE budget_id = $1 AND transaction_id = $2 AND deleted = FALSE`,
		budgetId, txnId,
	)
}
