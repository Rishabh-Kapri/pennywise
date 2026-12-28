package service

import (
	"context"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// ReceiptAnswers does what a person says about their bill.
type ReceiptAnswers struct {
	shelf     receiptShelf
	settler   receiptSettler
	booker    receiptBooker
	accounts  repository.AccountRepository
	payments  repository.TransactionRepository
	documents receiptDocuments
}

// ReceiptFinish is what a person says about a bill that waits: the payment it
// belongs to, or the transaction to add. No category keeps the split that was
// read.
type ReceiptFinish struct {
	TransactionID *uuid.UUID `json:"transactionId"`
	AccountID     uuid.UUID  `json:"accountId"`
	PayeeName     string     `json:"payeeName"`
	Date          string     `json:"date"`
	Amount        float64    `json:"amount"`
	CategoryID    *uuid.UUID `json:"categoryId"`
}

// Finish settles a waiting bill the way its owner says.
func (s ReceiptAnswers) Finish(ctx context.Context, id uuid.UUID, in ReceiptFinish) (model.ReceiptUploadView, error) {
	var none model.ReceiptUploadView
	if _, err := s.shelf.own(ctx, id); err != nil {
		return none, err
	}
	budgetID := utils.MustBudgetID(ctx)
	if in.TransactionID == nil {
		in.PayeeName = strings.TrimSpace(in.PayeeName)
		in.Amount = math.Round(in.Amount*100) / 100
		day, err := time.Parse(time.DateOnly, in.Date)
		switch {
		case in.PayeeName == "":
			return none, errs.New(errs.CodeInvalidArgument, "Enter who you paid.")
		case !(in.Amount > 0) || math.IsInf(in.Amount, 0):
			return none, errs.New(errs.CodeInvalidArgument, "Enter an amount above zero.")
		case err != nil || day.After(time.Now().Add(24*time.Hour)):
			return none, errs.New(errs.CodeInvalidArgument, "Choose the date you paid.")
		}
		if err := checkPaidFrom(ctx, s.accounts, budgetID, in.AccountID); err != nil {
			return none, err
		}
	}
	err := s.settler.settle(ctx, id, func(ctx context.Context, u *model.ReceiptUpload) (*uuid.UUID, error) {
		if u.TransactionID != nil {
			return nil, errReceiptSettled
		}
		if in.TransactionID != nil {
			txn, err := s.payments.GetById(ctx, budgetID, *in.TransactionID)
			if err != nil || txn.Deleted || txn.Amount >= 0 || txn.TransferAccountID != nil {
				return nil, errs.New(errs.CodeInvalidArgument, "That payment isn't there any more.")
			}
			u.Matched = true
			return in.TransactionID, nil
		}
		draft := model.ReceiptDraft{Shop: in.PayeeName, Date: in.Date, Amount: in.Amount, CategoryID: in.CategoryID}
		if draft.CategoryID == nil {
			if read, _ := receiptDraft(*u); samePaise(read.Amount, in.Amount) {
				draft.Parts = read.Parts
			}
			if draft.Parts == nil {
				return nil, errs.New(errs.CodeInvalidArgument, "Choose a category.")
			}
		}
		u.AccountID, u.Matched = in.AccountID, false
		return s.createSeparate(ctx, *u, draft, model.TransactionStatusManual)
	})
	if err != nil {
		return none, err
	}
	return s.shelf.viewOwn(ctx, id)
}

// Separate takes a bill off the payment it joined and adds it as its own
// transaction, or leaves it waiting when something is missing.
func (s ReceiptAnswers) Separate(ctx context.Context, id uuid.UUID) (model.ReceiptUploadView, error) {
	if _, err := s.shelf.own(ctx, id); err != nil {
		return model.ReceiptUploadView{}, err
	}
	var previous *uuid.UUID
	err := s.settler.settle(ctx, id, func(ctx context.Context, u *model.ReceiptUpload) (*uuid.UUID, error) {
		if !u.Matched || u.DocumentID == nil {
			return nil, errs.New(errs.CodeJobInvalidState, "This bill isn't on a payment that was already there.")
		}
		previous = u.TransactionID
		document := *u.DocumentID
		u.TransactionID, u.DocumentID, u.Matched = nil, nil, false
		// First, so the bill isn't deleted along with the document.
		if err := s.shelf.uploads.Save(ctx, *u); err != nil {
			return nil, err
		}
		if err := s.documents.Detach(ctx, document); err != nil {
			return nil, err
		}
		draft, missing := receiptDraft(*u)
		if missing != "" {
			u.Problem = missing
			return nil, nil
		}
		return s.createSeparate(ctx, *u, draft, model.TransactionStatusUnapproved)
	})
	if err != nil {
		return model.ReceiptUploadView{}, err
	}
	if previous != nil {
		s.settler.memory.Unread(ctx, *previous)
	}
	return s.shelf.viewOwn(ctx, id)
}

// createSeparate is for an explicit decision to add a new payment. Respect
// that choice for existing candidates, but ask again if a bank alert won the
// race while we waited. If we win, the alert will find the attached receipt.
func (s ReceiptAnswers) createSeparate(ctx context.Context, u model.ReceiptUpload, d model.ReceiptDraft, status model.TransactionStatus) (*uuid.UUID, error) {
	before, err := s.shelf.payments(ctx, u, d)
	if err != nil {
		return nil, err
	}
	if err := s.payments.LockForDedupe(ctx, u.BudgetID, u.AccountID, -d.Amount); err != nil {
		return nil, err
	}
	after, err := s.shelf.payments(ctx, u, d)
	if err != nil {
		return nil, err
	}
	for _, payment := range after {
		if !slices.ContainsFunc(before, func(p model.ReceiptPayment) bool { return p.ID == payment.ID }) {
			return nil, errs.New(errs.CodeJobInvalidState, "A matching payment just arrived. Reload the bill and check the payment before adding it.")
		}
	}
	return s.booker.create(ctx, u, d, status)
}
