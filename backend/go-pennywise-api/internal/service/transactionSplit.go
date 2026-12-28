package service

import (
	"context"
	"math"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

// keepSplit carries found's split into an edit that didn't mention it, such as
// one from an app that doesn't know about splits. An edit the split no longer
// fits is refused: guessing would file money under the wrong category.
func keepSplit(found, txn *model.Transaction) error {
	if txn.CategoryParts != nil || len(found.CategoryParts) == 0 {
		return nil
	}
	if txn.CategoryID == nil || *txn.CategoryID != *found.CategoryID ||
		math.Round(txn.Amount*100) != math.Round(found.Amount*100) {
		return errs.New(errs.CodeInvalidArgument,
			"this payment is split over several categories; change or remove the split along with its amount or category")
	}
	txn.CategoryParts = found.CategoryParts
	return nil
}

// applySplit checks txn's category parts and sets its category to the largest.
func (s transactionRules) applySplit(
	ctx context.Context,
	budgetID uuid.UUID,
	txn *model.Transaction,
	p txnParties,
) error {
	if len(txn.CategoryParts) == 0 {
		txn.CategoryParts = nil
		return nil
	}
	if p.payee.TransferAccountID != nil {
		return errs.New(errs.CodeInvalidArgument, "a transfer can't be split; remove the split first")
	}
	if !isBudgetAccount(p.account.Type) {
		return errs.New(errs.CodeInvalidArgument, "category is not allowed on tracking accounts")
	}
	parts, main, err := txn.CategoryParts.Split(txn.Amount)
	if err != nil {
		return err
	}
	for _, part := range parts {
		category, err := s.category(ctx, budgetID, part.CategoryID)
		if err != nil {
			return err
		}
		if category.IsSystem {
			return errs.New(errs.CodeInvalidArgument, "income can't be part of a split")
		}
	}
	txn.CategoryParts, txn.CategoryID = parts, &main
	return nil
}
