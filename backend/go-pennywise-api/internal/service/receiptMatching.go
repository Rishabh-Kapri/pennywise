package service

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// ReceiptMatching settles a bill from what cipher read: it joins the payment it
// belongs to, or becomes a transaction waiting for approval. One that can't be
// settled safely waits for the person who added it.
type ReceiptMatching struct {
	shelf    receiptShelf
	settler  receiptSettler
	booker   receiptBooker
	payments repository.TransactionRepository
	access   *DocumentAccessPolicy
}

// Save settles a bill cipher has read. Safe to repeat: a bill already settled,
// by an earlier attempt or a person, is left alone.
func (s ReceiptMatching) Save(ctx context.Context, id uuid.UUID) error {
	budgetID := utils.MustBudgetID(ctx)
	u, err := s.shelf.uploads.Get(ctx, budgetID, id)
	if errors.Is(err, repository.ErrNotFound) {
		return nil // discarded meanwhile
	}
	if err != nil {
		return err
	}
	if ctx, err = s.access.As(utils.WithUserID(ctx, u.UploadedBy), u.UploadedBy); err != nil {
		return err
	}
	err = s.settler.settle(WithAuditSource(ctx, "RECEIPT"), id, func(ctx context.Context, u *model.ReceiptUpload) (*uuid.UUID, error) {
		if u.TransactionID != nil || u.Receipt == nil {
			return nil, nil
		}
		draft, missing := receiptDraft(*u)
		// A payment with the same number cannot validate a misread total.
		// The waiting view still offers candidate payments for manual linking.
		if missing != "" {
			u.Problem = missing
			return nil, nil
		}
		if err := s.payments.LockForDedupe(ctx, budgetID, u.AccountID, -draft.Amount); err != nil {
			return nil, err
		}
		payments, err := s.shelf.payments(ctx, *u, draft)
		if err != nil {
			return nil, err
		}
		if len(payments) > 0 {
			only := len(payments) == 1 || !samePaise(payments[1].Amount, draft.Amount)
			if p := payments[0]; only && samePaise(p.Amount, draft.Amount) && !p.HasDocuments {
				u.Matched = true
				return &p.ID, nil
			}
			u.Problem = "This may be a payment you already have."
			return nil, nil
		}
		return s.booker.create(ctx, *u, draft, model.TransactionStatusUnapproved)
	})
	if !errors.Is(err, ErrAccountClosed) {
		return err
	}
	// The account closed while the bill was read. Retrying can't help, so its
	// owner chooses the account.
	return s.settler.settle(ctx, id, func(_ context.Context, u *model.ReceiptUpload) (*uuid.UUID, error) {
		if u.TransactionID == nil {
			u.Problem = "The account you paid from is closed. Choose another, or reopen it."
		}
		return nil, nil
	})
}
