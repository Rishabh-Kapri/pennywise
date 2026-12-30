package service

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

// transactionStore is the transaction repository with the locks every write
// takes first.
type transactionStore struct {
	repository.TransactionRepository
}

// lock locks a live transaction until the database transaction
// ends, together with the other half if it is a transfer (see
// [repository.TransactionRepository.LockVersion]), and returns the row as read
// under the lock. A non-nil ifMatch must equal the version (else a version
// conflict). Call it first inside dbTxn.Do.
//
// Locking even without If-Match is what stops two deletes or two edits of
// the same row from both acting on the copy they read.
func (s transactionStore) lock(
	ctx context.Context, budgetId, id uuid.UUID, ifMatch *int64,
) (*model.Transaction, error) {
	if err := s.lockRow(ctx, budgetId, id, ifMatch); err != nil {
		return nil, err
	}
	locked, err := s.GetById(ctx, budgetId, id)
	if errors.Is(err, repository.ErrNotFound) || (err == nil && locked == nil) {
		return nil, txnNotFound(id)
	}
	if err != nil {
		return nil, errs.Wrap(errs.CodeTransactionLookupFailed, "error getting transaction", err)
	}
	if locked.ID != id {
		return nil, errs.New(errs.CodeTransactionLookupFailed, "transaction id mismatch")
	}
	return locked, nil
}

// lockRow is lock without reading the row back.
func (s transactionStore) lockRow(ctx context.Context, budgetId, id uuid.UUID, ifMatch *int64) error {
	version, err := s.LockVersion(ctx, budgetId, id)
	if errors.Is(err, repository.ErrNotFound) {
		return txnNotFound(id)
	}
	if err != nil {
		return errs.Wrap(errs.CodeTransactionLookupFailed, "error locking transaction", err)
	}
	if ifMatch != nil && version != *ifMatch {
		return errs.New(errs.CodeTransactionVersionConflict,
			"the transaction changed after you loaded it (now version %d, you had %d); reload and try again",
			version, *ifMatch)
	}
	return nil
}

// lockOrder returns the ids in the order a batch locks them, so two batches
// can't each hold a row the other needs next.
func lockOrder(versions map[uuid.UUID]int64) []uuid.UUID {
	return slices.SortedFunc(maps.Keys(versions), func(a, b uuid.UUID) int {
		return strings.Compare(a.String(), b.String())
	})
}

// txnNotFound is the lookup error for a missing transaction; it wraps
// [repository.ErrNotFound].
func txnNotFound(id uuid.UUID) error {
	return errs.Wrap(errs.CodeTransactionLookupFailed, fmt.Sprintf("transaction %v", id), repository.ErrNotFound)
}

// currentVersion locks the live transaction and returns its version.
func (s transactionStore) currentVersion(ctx context.Context, budgetId, id uuid.UUID) (int64, error) {
	version, err := s.LockVersion(ctx, budgetId, id)
	if errors.Is(err, repository.ErrNotFound) {
		return 0, errs.New(errs.CodeTransactionLookupFailed, "transaction not found for id %v", id)
	}
	if err != nil {
		return 0, errs.Wrap(errs.CodeTransactionLookupFailed, "error reading transaction version", err)
	}
	return version, nil
}

// An edit can move either leg to another account. Acquire the checkpoint
// locks for both old and new accounts before the first ledger write.
func (s transactionStore) lockTransferAccounts(ctx context.Context, budgetID uuid.UUID, accounts ...*uuid.UUID) error {
	var ids []uuid.UUID
	for _, id := range accounts {
		if id != nil && !slices.Contains(ids, *id) {
			ids = append(ids, *id)
		}
	}
	if len(ids) < 2 {
		return nil
	}
	if err := s.LockTransferAccounts(ctx, budgetID, ids); err != nil {
		return errs.Wrap(errs.CodeTransactionLookupFailed, "error locking transfer accounts", err)
	}
	return nil
}
