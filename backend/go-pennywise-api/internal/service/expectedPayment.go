package service

import (
	"context"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/google/uuid"
)

var ErrInvalidExpected = errors.New("say who owes it, an amount above 0 and a valid due date")

// ExpectedPayments tracks money someone expects back. It only ever links to
// transactions that exist; it never creates one.
type ExpectedPayments struct {
	Repo  repository.ExpectedPaymentRepository
	Sync  repository.AlertRepository
	Audit repository.AuditedTxn
	Tx    repository.DBTxn
}

func (s ExpectedPayments) List(ctx context.Context, transaction *uuid.UUID) ([]model.ExpectedPayment, error) {
	budget, today := utils.MustBudgetID(ctx), dayFrom(0)
	list, err := s.Repo.ExpectedPayments(ctx, budget, transaction, today)
	if err != nil {
		return nil, err
	}
	gaps, err := s.Sync.MailGaps(ctx, budget)
	return withFollow(list, today, len(gaps) > 0), err
}

func (s ExpectedPayments) Candidates(ctx context.Context, id uuid.UUID) ([]model.ExpectedTransaction, error) {
	return s.Repo.ExpectedCandidates(ctx, utils.MustBudgetID(ctx), id)
}

func (s ExpectedPayments) Create(ctx context.Context, in model.ExpectedPaymentInput) (uuid.UUID, error) {
	id := uuid.New()
	if in.Kind != "refund" && in.Kind != "reimbursement" && in.Kind != "lent" {
		return id, ErrInvalidExpected
	}
	return id, s.save(ctx, id, in, "EXPECT_PAYMENT", true)
}

func (s ExpectedPayments) Update(ctx context.Context, id uuid.UUID, in model.ExpectedPaymentInput) error {
	return s.save(ctx, id, in, "UPDATE_EXPECTED_PAYMENT", false)
}

func (s ExpectedPayments) save(ctx context.Context, id uuid.UUID, in model.ExpectedPaymentInput, kind string, create bool) error {
	in.Party, in.Note = strings.TrimSpace(in.Party), strings.TrimSpace(in.Note)
	if in.DueDate != nil && *in.DueDate == "" {
		in.DueDate = nil
	}
	if in.DueDate != nil {
		if day, err := time.Parse(time.DateOnly, *in.DueDate); err != nil || day.Year() < 1900 {
			return ErrInvalidExpected
		}
	}
	if in.Party == "" || len(in.Party) > 200 || len(in.Note) > 1000 || !validMoney(in.Amount) {
		return ErrInvalidExpected
	}
	op := operation(ctx, kind)
	return s.Audit.Do(ctx, op, func(ctx context.Context) error { return s.Repo.SaveExpected(ctx, op, id, in, create) })
}

func (s ExpectedPayments) Delete(ctx context.Context, id uuid.UUID) error {
	op := operation(ctx, "REMOVE_EXPECTED_PAYMENT")
	return s.Audit.Do(ctx, op, func(ctx context.Context) error { return s.Repo.DeleteExpected(ctx, op, id) })
}

func (s ExpectedPayments) Match(ctx context.Context, id, transaction uuid.UUID, useCategory bool, part *uuid.UUID) error {
	op := operation(ctx, "MATCH_EXPECTED_PAYMENT")
	return s.Audit.Do(ctx, op, func(ctx context.Context) error {
		return s.Repo.MatchExpected(ctx, op, id, transaction, useCategory, part)
	})
}

// Refuse says a credit isn't this one, so it isn't suggested again.
func (s ExpectedPayments) Refuse(ctx context.Context, id, transaction uuid.UUID) error {
	op := operation(ctx, "REFUSE_EXPECTED_PAYMENT")
	return s.Audit.Do(ctx, op, func(ctx context.Context) error { return s.Repo.RefuseExpected(ctx, op, id, transaction) })
}

func (s ExpectedPayments) Unmatch(ctx context.Context, id, transaction uuid.UUID) error {
	op := operation(ctx, "UNMATCH_EXPECTED_PAYMENT")
	return s.Audit.Do(ctx, op, func(ctx context.Context) error { return s.Repo.UnmatchExpected(ctx, op, id, transaction) })
}

// Undo takes back a Match or a Refuse, so the credit is asked about again.
func (s ExpectedPayments) Undo(ctx context.Context, id, transaction uuid.UUID) error {
	op := operation(ctx, "UNDO_EXPECTED_ANSWER")
	return s.Audit.Do(ctx, op, func(ctx context.Context) error { return s.Repo.UndoExpected(ctx, op, id, transaction) })
}

// validMoney reports whether v is a positive amount in whole paise that fits
// the money columns.
func validMoney(v float64) bool {
	return v > 0 && v < 1e12 && math.Round(v*100)/100 == v
}
