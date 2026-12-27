package repository

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
)

type LoanMetadataRepository interface {
	GetAllByBudgetId(ctx context.Context, budgetId uuid.UUID) ([]model.LoanMetadata, error)
	// Each method acts only on a live account of budgetId; another budget's
	// account is ErrNotFound. Create and Update also need the account to be
	// a loan type and the category, if any, to be in the budget.
	GetByAccountId(ctx context.Context, budgetId, accountId uuid.UUID) (*model.LoanMetadata, error)
	Create(ctx context.Context, budgetId uuid.UUID, loan model.LoanMetadata) (*model.LoanMetadata, error)
	Update(ctx context.Context, budgetId, accountId uuid.UUID, loan model.LoanMetadata) (*model.LoanMetadata, error)
	Delete(ctx context.Context, budgetId, accountId uuid.UUID) error
}

// LoanSplits divides loan payments between linked loans.
type LoanSplits interface {
	Links(context.Context, uuid.UUID) (model.LoanLinks, error)
	// SaveSplit returns the new revision, which the next save must name.
	SaveSplit(context.Context, model.AuditOperation, model.LoanSplit) (int64, error)
}

// LoanBalanceChecks keeps the balances a lender reported.
type LoanBalanceChecks interface {
	BalanceChecks(ctx context.Context, budgetId, accountId uuid.UUID) ([]model.LoanBalanceCheck, error)
	// SaveBalanceCheck replaces the check on its date; a nil outstanding removes it.
	SaveBalanceCheck(ctx context.Context, op model.AuditOperation, accountId uuid.UUID, asOf string, outstanding *float64) error
}

// LoanPrepayments keeps the payments that count toward a loan.
type LoanPrepayments interface {
	// Postings lists the payments that count toward a loan, newest first.
	Postings(ctx context.Context, budgetId, accountId uuid.UUID) ([]model.LoanPosting, error)
	SavePrepayment(context.Context, model.AuditOperation, model.LoanPrepayment) error
	RemovePrepayment(ctx context.Context, op model.AuditOperation, accountId, paymentId uuid.UUID) error
}

// LoanSettlements closes and reopens loans.
type LoanSettlements interface {
	// SaveSettlement closes the loan and ends its link; ReopenLoan undoes both.
	SaveSettlement(context.Context, model.AuditOperation, model.LoanSettlement) error
	ReopenLoan(ctx context.Context, op model.AuditOperation, accountId uuid.UUID) error
}

type LoanLinksRepository interface {
	LoanSplits
	LoanBalanceChecks
	LoanPrepayments
	LoanSettlements
}
