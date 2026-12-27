package postgres

import (
	"context"
	"errors"
	"fmt"
	"math"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// transactionDeduper keeps one payment to one transaction.
type transactionDeduper struct {
	BaseRepository
	writer transactionWriter
}

// CreateDeduped inserts a transaction but treats a (budget_id, dedupe_hash)
// conflict as "already created": it returns the existing row and created=false
// instead of a unique-violation error, so pipeline activity retries are
// idempotent. Transactions without a dedupe hash always insert.
func (r *transactionDeduper) CreateDeduped(
	ctx context.Context,
	txn model.Transaction,
) (*model.Transaction, bool, error) {
	if txn.DedupeHash == nil || *txn.DedupeHash == "" {
		created, err := r.writer.insert(ctx, txn, "")
		return created, err == nil, err
	}

	created, err := r.writer.insert(ctx, txn, `
		ON CONFLICT (budget_id, dedupe_hash) WHERE dedupe_hash IS NOT NULL and deleted = FALSE
		DO NOTHING`)
	if err == nil {
		return created, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, false, err
	}

	// Conflict: fetch the already-committed row.
	existing, err := r.FindByDedupeHash(ctx, txn.BudgetID, *txn.DedupeHash)
	if err != nil {
		return nil, false, err
	}
	if existing == nil {
		return nil, false, pgx.ErrNoRows
	}
	return existing, false, nil
}

// LockForDedupe implements [repository.TransactionRepository]. The lock is a
// transaction-level advisory lock, so it does nothing outside a transaction. It
// takes the amount's rupee and the next one up, so two amounts within a rupee
// (a bill and its rounded payment) always share a lock. Smaller first, or two
// callers could wait on each other.
func (r *transactionDeduper) LockForDedupe(
	ctx context.Context,
	budgetID, accountID uuid.UUID,
	amount float64,
) error {
	rupee := int64(math.Floor(math.Round(amount*100) / 100))
	for _, n := range []int64{rupee, rupee + 1} {
		key := fmt.Sprintf("dedupe|%s|%s|%d", budgetID, accountID, n)
		if _, err := r.Executor(ctx).Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, key); err != nil {
			return err
		}
	}
	return nil
}

// FindByDedupeHash implements [repository.TransactionRepository].
func (r *transactionDeduper) FindByDedupeHash(
	ctx context.Context,
	budgetID uuid.UUID,
	hash string,
) (*model.Transaction, error) {
	existing, err := queryOne(ctx, r, byName[model.Transaction], `
		SELECT id, amount, budget_id, `+transactionStatus+`, summary, payee_id, category_id, category_parts, created_at, version
		FROM transactions
		WHERE budget_id = $1 AND dedupe_hash = $2 AND deleted = FALSE`, budgetID, hash)
	return existing, orNotFound(err, nil)
}
