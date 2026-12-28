package postgres

import (
	"context"
	"fmt"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
)

type transactionWriter struct {
	BaseRepository
}

func (r *transactionWriter) Create(ctx context.Context, txn model.Transaction) ([]model.Transaction, error) {
	created, err := r.insert(ctx, txn, "")
	if err != nil {
		return nil, err
	}
	return []model.Transaction{*created}, nil
}

func (r *transactionWriter) insert(ctx context.Context, txn model.Transaction, onConflict string) (*model.Transaction, error) {
	return queryOne(ctx, r, byName[model.Transaction], `
		INSERT INTO transactions (
			budget_id, date, payee_id, category_id, account_id, note, amount, dedupe_hash, status,
			raw_bank_text, summary, transfer_account_id, transfer_transaction_id, tag_ids,
			location_lat, location_lng, location_name, location_source, category_parts
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19)
		`+onConflict+`
		RETURNING id, amount, budget_id, status, summary, version`,
		txn.BudgetID, txn.Date, txn.PayeeID, txn.CategoryID, txn.AccountID, txn.Note, txn.Amount, txn.DedupeHash, txn.Status,
		txn.RawBankText, txn.Summary, txn.TransferAccountID, txn.TransferTransactionID, txn.TagIDs,
		txn.LocationLat, txn.LocationLng, txn.LocationName, txn.LocationSource, txn.CategoryParts,
	)
}

// Match invalidate_account_anchor's keys and lock order across both inserts.
// Otherwise opposite transfers can each hold the lock the other needs next.
func (r *transactionWriter) LockTransferAccounts(ctx context.Context, budgetID uuid.UUID, accountIDs []uuid.UUID) error {
	_, err := r.Executor(ctx).Exec(ctx, `
		SELECT pg_advisory_xact_lock(hashtextextended('anchor:' || id::text, 0))
		FROM accounts WHERE budget_id = $1 AND id = ANY($2::uuid[])
		ORDER BY id`, budgetID, accountIDs)
	return err
}

// LockVersion implements [repository.TransactionRepository].
func (r *transactionWriter) LockVersion(ctx context.Context, budgetId, id uuid.UUID) (int64, error) {
	// ORDER BY runs before the lock, so rows are locked in id order.
	locked, err := queryAll(ctx, r, byName[model.Transaction], `
		SELECT t.id, t.version FROM transactions t
		WHERE t.budget_id = $1 AND t.deleted = FALSE
		  AND (t.id = $2 OR t.id = (
		    SELECT transfer_transaction_id FROM transactions
		    WHERE budget_id = $1 AND id = $2 AND deleted = FALSE))
		ORDER BY t.id
		FOR UPDATE OF t`, budgetId, id)
	if err != nil {
		return 0, err
	}
	for _, txn := range locked {
		if txn.ID == id {
			return txn.Version, nil
		}
	}
	return 0, repository.ErrNotFound
}

func (r *transactionWriter) Update(
	ctx context.Context,
	budgetId uuid.UUID,
	id uuid.UUID,
	txn model.Transaction,
) error {
	return r.execOne(ctx, fmt.Errorf("transaction not found for id %v: %w", id, errNoRows), `
		UPDATE transactions SET
			date = $1,
			payee_id = $2,
			category_id = $3,
			account_id = $4,
			note = $5,
			amount = $6,
			transfer_account_id = $7,
			transfer_transaction_id = $8,
			tag_ids = $9,
			status = $10,
			location_lat = $11,
			location_lng = $12,
			location_name = $13,
			location_source = $14,
			category_parts = $17,
			updated_at = NOW(),
			version = version + 1
		WHERE budget_id = $15 AND id = $16 AND deleted = FALSE`,
		txn.Date, txn.PayeeID, txn.CategoryID, txn.AccountID, txn.Note, txn.Amount,
		txn.TransferAccountID, txn.TransferTransactionID, txn.TagIDs, txn.Status,
		txn.LocationLat, txn.LocationLng, txn.LocationName, txn.LocationSource,
		budgetId, id, txn.CategoryParts,
	)
}

// UpdateLocation sets or clears (all-nil) the location fields without touching
// the rest of the transaction.
func (r *transactionWriter) UpdateLocation(
	ctx context.Context,
	budgetId uuid.UUID,
	id uuid.UUID,
	lat *float64,
	lng *float64,
	name *string,
	source *model.LocationSource,
) error {
	return r.execOne(ctx, fmt.Errorf("transaction not found for id %v: %w", id, errNoRows), `
			UPDATE transactions SET
				location_lat = $1,
				location_lng = $2,
				location_name = $3,
				location_source = $4,
				updated_at = NOW(),
				version = version + 1
			WHERE budget_id = $5 AND id = $6 AND deleted = FALSE
		`, lat, lng, name, source, budgetId, id)
}

// TransitionStatus implements [repository.TransactionRepository]. It leaves
// updated_at alone: it orders the running balance and the page cursor, and a
// review decision mustn't move a transaction in the list.
func (r *transactionWriter) TransitionStatus(
	ctx context.Context,
	budgetId, id uuid.UUID,
	from, to model.TransactionStatus,
) (bool, error) {
	return r.execChanged(ctx, `
		UPDATE transactions SET status = $1, version = version + 1
		WHERE budget_id = $2 AND id = $3 AND status = $4 AND deleted = FALSE`, to, budgetId, id, from)
}

func (r *transactionWriter) DeleteById(ctx context.Context, budgetId uuid.UUID, id uuid.UUID) error {
	return r.execOne(ctx, fmt.Errorf("no transaction %v in budget %v: %w", id, budgetId, errNoRows), `
			UPDATE transactions
			SET deleted = TRUE, version = version + 1, updated_at = NOW()
			WHERE budget_id = $1 AND id = $2 AND deleted = FALSE
			`, budgetId, id)
}
