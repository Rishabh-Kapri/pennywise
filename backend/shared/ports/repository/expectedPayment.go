package repository

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
)

type ExpectedPaymentRepository interface {
	// ExpectedPayments lists the budget's expected payments, or only the ones
	// about or matched to a transaction. today decides what is overdue.
	ExpectedPayments(ctx context.Context, budget uuid.UUID, transaction *uuid.UUID, today string) ([]model.ExpectedPayment, error)
	// ExpectedCandidates lists posted credits that could settle it, best first.
	ExpectedCandidates(ctx context.Context, budget, id uuid.UUID) ([]model.ExpectedTransaction, error)
	// SaveExpected creates (new) or changes an expected payment. Its kind and
	// transaction never change after that.
	SaveExpected(ctx context.Context, op model.AuditOperation, id uuid.UUID, in model.ExpectedPaymentInput, create bool) error
	DeleteExpected(ctx context.Context, op model.AuditOperation, id uuid.UUID) error
	// MatchExpected links a posted credit. useCategory also gives the credit
	// the category of the purchase; part picks one of a split purchase's
	// categories when the amount doesn't say which. ErrAuditConflict when the credit already
	// settles another expected payment, ErrNotFound when it cancels a card EMI.
	MatchExpected(ctx context.Context, op model.AuditOperation, id, transaction uuid.UUID, useCategory bool, part *uuid.UUID) error
	// RefuseExpected keeps a credit from being suggested for it again.
	RefuseExpected(ctx context.Context, op model.AuditOperation, id, transaction uuid.UUID) error
	// UnmatchExpected takes a credit off, and refuses it too.
	UnmatchExpected(ctx context.Context, op model.AuditOperation, id, transaction uuid.UUID) error
	// UndoExpected takes back what was said about a credit, matched or refused,
	// so it can be suggested again. A category the match gave it goes back to
	// what it was, unless the credit was changed since.
	UndoExpected(ctx context.Context, op model.AuditOperation, id, transaction uuid.UUID) error

	// RefundNotices lists the refunds shops announced that nobody has answered.
	RefundNotices(ctx context.Context, budget uuid.UUID) ([]model.RefundNotice, error)
	// SaveRefundNotice keeps one to ask about, unless the refund is known: told
	// by another message, or expected already. Run it inside a transaction.
	SaveRefundNotice(ctx context.Context, budget uuid.UUID, r model.RefundRead) error
	// AcceptRefundNotice turns an open notice into an expected refund of
	// purchase, or of none, and returns its id.
	AcceptRefundNotice(ctx context.Context, op model.AuditOperation, id uuid.UUID, purchase *uuid.UUID) (uuid.UUID, error)
	DismissRefundNotice(ctx context.Context, budget, id uuid.UUID) error
}
