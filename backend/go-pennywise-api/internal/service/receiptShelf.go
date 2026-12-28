package service

import (
	"context"
	"time"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// receiptMatchDays is how far apart a bill and its payment can be dated.
const receiptMatchDays = 2

var errReceiptSettled = errs.New(errs.CodeJobInvalidState, "This bill has already been added.")

// receiptShelf finds bills added on their own and shows them to their owners.
type receiptShelf struct {
	uploads repository.ReceiptUploadRepository
}

// own is a bill of the caller's. Nobody else is told it exists.
func (s receiptShelf) own(ctx context.Context, id uuid.UUID) (*model.ReceiptUpload, error) {
	user, err := utils.UserIDFromContext(ctx)
	if err != nil {
		return nil, err
	}
	u, err := s.uploads.Get(ctx, utils.MustBudgetID(ctx), id)
	if err != nil {
		return nil, err
	}
	if u.UploadedBy != user {
		return nil, repository.ErrNotFound
	}
	return u, nil
}

func (s receiptShelf) viewOwn(ctx context.Context, id uuid.UUID) (model.ReceiptUploadView, error) {
	u, err := s.own(ctx, id)
	if err != nil {
		return model.ReceiptUploadView{}, err
	}
	return s.view(ctx, *u)
}

func (s receiptShelf) view(ctx context.Context, u model.ReceiptUpload) (model.ReceiptUploadView, error) {
	v := model.ReceiptUploadView{
		ID: u.ID, Status: model.ReceiptUploadReading, AccountID: u.AccountID, MimeType: u.MimeType, CreatedAt: u.CreatedAt,
	}
	if u.TransactionID != nil {
		v.Status = model.ReceiptUploadAdded
		if u.Matched {
			v.Status = model.ReceiptUploadMatched
		}
		var err error
		v.Transaction, err = s.uploads.Payment(ctx, u.BudgetID, *u.TransactionID)
		return v, err
	}
	v.Problem = u.Problem
	if v.Problem == "" && time.Since(u.RequestedAt) > receiptWait {
		v.Problem = "Reading this bill took too long. Read it again, or fill it in yourself."
	}
	if v.Problem == "" {
		return v, nil
	}
	v.Status = model.ReceiptUploadWaiting
	draft, _ := receiptDraft(u)
	v.Draft = &draft
	var err error
	v.Payments, err = s.payments(ctx, u, draft)
	return v, err
}

// payments are the ones a bill may belong to. A bill whose date wasn't read is
// looked for around the day it was added.
func (s receiptShelf) payments(ctx context.Context, u model.ReceiptUpload, d model.ReceiptDraft) ([]model.ReceiptPayment, error) {
	if d.Amount <= 0 {
		return nil, nil
	}
	date := d.Date
	if date == "" {
		date = u.CreatedAt.Format(time.DateOnly)
	}
	return s.uploads.Payments(ctx, u.BudgetID, u.AccountID, d.Amount, date, receiptMatchDays)
}
