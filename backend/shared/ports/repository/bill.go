package repository

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
)

// BillStore holds bills and the debits that paid them.
type BillStore interface {
	// BillSource is the source_key of the message a bill was read from:
	// source:provider:external id. ErrNotFound when it has none.
	BillSource(ctx context.Context, budgetID, id uuid.UUID) (string, error)
	// Bills lists bills due up to the given day: every open one, and settled
	// ones due on or after since.
	Bills(ctx context.Context, budget uuid.UUID, since, today, until string) ([]model.Bill, error)
	// AddOccurrence records a tracked rule's occurrence once. A bill that
	// already arrived for it is adopted instead of adding a second.
	AddOccurrence(ctx context.Context, rule model.RecurringTransaction, date model.Date) error
	// NeedsRefresh reports missing (rule, period) pairs or a payment ready to match.
	NeedsRefresh(ctx context.Context, budget uuid.UUID, rules []uuid.UUID, periods []string) (bool, error)
	// MatchPayments links open bills to debits that are surely them. A nil
	// budget covers every budget.
	MatchPayments(ctx context.Context, budget *uuid.UUID) error
	// SaveNotice puts what a biller sent on the bill for that period, or adds
	// one. Reading the same or a repeated notice again changes nothing more.
	// Bills with different connection numbers are never the same one. When a
	// number is missing and the amounts differ, it is added with a problem that
	// asks the person.
	// It returns the bill the notice is about.
	SaveNotice(ctx context.Context, budget uuid.UUID, notice model.BillNotice) (uuid.UUID, error)
	// BillFiles are a bill's saved PDFs.
	BillFiles(ctx context.Context, budget, id uuid.UUID) ([]model.BillFile, error)
	// KeepBillFiles puts the files already saved from a message on this bill
	// and returns their positions.
	KeepBillFiles(ctx context.Context, budget, id uuid.UUID, sourceKey string) ([]int, error)
	// AddBillFile records a stored PDF. False when it was already recorded.
	AddBillFile(ctx context.Context, budget, id uuid.UUID, file model.BillFile) (bool, error)
	// AttachBillFiles makes a paid bill's PDFs documents of its payment, and
	// takes them off one that is no longer it. A nil budget covers every budget.
	AttachBillFiles(ctx context.Context, budget *uuid.UUID) error
	SaveBill(ctx context.Context, op model.AuditOperation, id uuid.UUID, in model.BillInput, create bool) error
	// PayBill links the debit that paid a bill, or unlinks it when nil.
	// ErrAuditConflict when the debit already paid another bill.
	PayBill(ctx context.Context, op model.AuditOperation, id uuid.UUID, transaction *uuid.UUID) error
	BillCandidates(ctx context.Context, budget, id uuid.UUID) ([]model.ExpectedTransaction, error)
}

// CardDues reads what card statements ask to be paid.
type CardDues interface {
	CardDues(ctx context.Context, budget uuid.UUID, today string) ([]model.CardDue, error)
	// ConfirmCardDue records or takes back the user's word that a statement is
	// settled.
	ConfirmCardDue(ctx context.Context, op model.AuditOperation, statement, account uuid.UUID, paid bool) error
}

// BillSuggestions finds payments that look like a bill nobody has set up.
type BillSuggestions interface {
	// Suggestions finds payees paid monthly that no rule tracks and the user
	// hasn't turned down.
	Suggestions(ctx context.Context, budget uuid.UUID, today string) ([]model.RecurringSuggestion, error)
	DismissSuggestion(ctx context.Context, budget, payee uuid.UUID) error
}

type BillRepository interface {
	BillStore
	CardDues
	BillSuggestions
}
