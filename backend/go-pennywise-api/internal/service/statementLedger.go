package service

import (
	"context"
	"math"
	"time"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

// statementLedger reads the budget's side of a reconciliation: an account's
// transactions and the names of what they point at.
type statementLedger struct {
	transactions repository.TransactionRepository
	accounts     repository.AccountRepository
	payees       repository.PayeesRepository
	categories   repository.CategoryRepository
	// sources holds the bank references used for matching.
	sources repository.TransactionSourceRepository
}

type ledgerNameIndex struct {
	accounts   map[uuid.UUID]string
	payees     map[uuid.UUID]string
	categories map[uuid.UUID]string
	// pickable are the categories a suggestion may use: not hidden or deleted.
	pickable map[uuid.UUID]string
}

func (s statementLedger) names(ctx context.Context, budgetID uuid.UUID) (*ledgerNameIndex, error) {
	idx := &ledgerNameIndex{
		accounts:   map[uuid.UUID]string{},
		payees:     map[uuid.UUID]string{},
		categories: map[uuid.UUID]string{},
		pickable:   map[uuid.UUID]string{},
	}
	accounts, err := s.accounts.GetAll(ctx, budgetID)
	if err != nil {
		return nil, errs.Wrap(errs.CodeAccountLookupFailed, "error loading accounts", err)
	}
	for _, a := range accounts {
		idx.accounts[a.ID] = a.Name
	}
	payees, err := s.payees.GetAll(ctx, budgetID)
	if err != nil {
		return nil, errs.Wrap(errs.CodePayeeLookupFailed, "error loading payees", err)
	}
	for _, p := range payees {
		idx.payees[p.ID] = p.Name
	}
	categories, err := s.categories.GetAll(ctx, budgetID)
	if err != nil {
		return nil, errs.Wrap(errs.CodeInternalError, "error loading categories", err)
	}
	for _, c := range categories {
		idx.categories[c.ID] = c.Name
		if !c.Hidden && !c.Deleted {
			idx.pickable[c.ID] = c.Name
		}
	}
	return idx, nil
}

// window loads the account's transactions over the statement period
// widened by the match window on both sides. Rejected rows are not part of the
// ledger and are left out.
func (s statementLedger) window(
	ctx context.Context,
	budgetID, accountID uuid.UUID,
	start, end string,
	names *ledgerNameIndex,
) ([]model.StatementLedgerTxn, error) {
	txns, err := s.nearby(ctx, budgetID, accountID, start, end)
	if err != nil {
		return nil, err
	}
	out := make([]model.StatementLedgerTxn, 0, len(txns))
	for _, t := range txns {
		if t.Status == model.TransactionStatusRejected {
			continue
		}
		lt := model.StatementLedgerTxn{
			ID:     t.ID,
			Date:   ledgerDate(string(t.Date)),
			Amount: t.Amount,
			Note:   t.Note,
			Status: t.Status,
		}
		if t.PayeeID != nil {
			lt.PayeeName = names.payees[*t.PayeeID]
		}
		if t.CategoryID != nil {
			lt.CategoryName = names.categories[*t.CategoryID]
		}
		out = append(out, lt)
	}
	if s.sources != nil && len(out) > 0 {
		ids := make([]uuid.UUID, len(out))
		for i, t := range out {
			ids[i] = t.ID
		}
		refs, err := s.sources.RefsByTransaction(ctx, budgetID, ids)
		if err != nil {
			// References only sharpen matching; without them it still works.
			logger.Logger(ctx).Warn("transaction references not loaded", "error", err)
		}
		for i := range out {
			out[i].Refs = refs[out[i].ID]
		}
	}
	return out, nil
}

// nearby are the account's transactions from start to end, widened
// by the match window on both sides.
func (s statementLedger) nearby(
	ctx context.Context,
	budgetID, accountID uuid.UUID,
	start, end string,
) ([]model.Transaction, error) {
	from := shiftDate(start, -statementMatchWindowDays)
	to := shiftDate(end, statementMatchWindowDays)
	txns, err := s.transactions.GetAll(ctx, budgetID, &model.TransactionFilter{
		AccountIDs: []uuid.UUID{accountID},
		StartDate:  &from,
		EndDate:    &to,
	})
	if err != nil {
		return nil, errs.Wrap(errs.CodeTransactionLookupFailed, "error loading transactions", err)
	}
	return txns, nil
}

// lockAndCheck takes the lock the email and SMS pipeline takes, so a bank
// alert for row's payment arriving now can't add it alongside the row, then
// reports whether a transaction for row's amount, within the match window of
// its date, was added to the account after snapshot. Ignore other rows booked
// by this batch. Two identical statement rows can be separate payments.
func (s statementLedger) lockAndCheck(
	ctx context.Context,
	budgetID, accountID uuid.UUID,
	row model.StatementRow,
	snapshot time.Time,
	batch map[uuid.UUID]bool,
) (bool, error) {
	amount := row.SignedAmount()
	if err := s.transactions.LockForDedupe(ctx, budgetID, accountID, amount); err != nil {
		return false, err
	}
	txns, err := s.nearby(ctx, budgetID, accountID, row.Date, row.Date)
	if err != nil {
		return false, err
	}
	for _, t := range txns {
		if t.Status != model.TransactionStatusRejected && t.CreatedAt.After(snapshot) &&
			!batch[t.ID] && math.Abs(t.Amount-amount) < amountEpsilon {
			return true, nil
		}
	}
	return false, nil
}

func shiftDate(date string, days int) string {
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		return date
	}
	return t.AddDate(0, 0, days).Format("2006-01-02")
}
