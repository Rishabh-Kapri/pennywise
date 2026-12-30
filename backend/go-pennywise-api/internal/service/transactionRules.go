package service

import (
	"context"
	"errors"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

// transactionRules decide which account, payee and category a transaction may have.
type transactionRules struct {
	budgets    repository.BudgetRepository
	accounts   repository.AccountRepository
	payees     repository.PayeesRepository
	categories repository.CategoryRepository
}

// validateTransactionPayload validates the payload of a transaction
func validateTransactionPayload(txn model.Transaction, budgetID uuid.UUID) error {
	if txn.BudgetID != budgetID {
		return errs.New(errs.CodeInvalidArgument, "transaction is not for this budget")
	}
	if txn.AccountID == nil {
		return errs.New(errs.CodeInvalidArgument, "account_id is required")
	}
	if txn.PayeeID == nil {
		return errs.New(errs.CodeInvalidArgument, "payee_id is required")
	}
	return txn.Date.Valid()
}

// txnParties are the records a transaction points at.
type txnParties struct {
	budget  *model.Budget
	account *model.Account
	payee   *model.Payee
	// transferAccount is the other side of a transfer, else nil.
	transferAccount *model.Account
}

func (s transactionRules) loadDependencies(
	ctx context.Context,
	budgetId uuid.UUID,
	txn model.Transaction,
) (p txnParties, err error) {
	if p.budget, err = s.budgets.GetById(ctx, budgetId); err != nil {
		return p, errs.Wrap(errs.CodeBudgetLookupFailed, "error fetching budget", err)
	}
	if p.account, err = s.accounts.GetById(ctx, budgetId, *txn.AccountID); err != nil {
		return p, errs.Wrap(errs.CodeAccountLookupFailed, "error getting account", err)
	}
	if p.payee, err = s.payees.GetById(ctx, budgetId, *txn.PayeeID); err != nil {
		return p, errs.Wrap(errs.CodePayeeLookupFailed, "error getting payee", err)
	}
	if p.payee.TransferAccountID != nil {
		if p.transferAccount, err = s.accounts.GetById(ctx, budgetId, *p.payee.TransferAccountID); err != nil {
			return p, errs.Wrap(errs.CodeAccountLookupFailed, "error getting transfer account", err)
		}
	}
	return p, nil
}

// ErrAccountClosed: the write would put money in a closed account.
var ErrAccountClosed = errors.New("reopen it or choose another account")

// checkOpen refuses a write that puts money in a closed account, on either side
// of a transfer. before is the transaction as saved, nil for a new one: a leg
// that keeps its account and amount moves nothing, so the history of a closed
// account can still be edited, and moved out of it.
//
// Call it inside the write's database transaction: the accounts it passes can't
// close before that ends.
func (s transactionRules) checkOpen(ctx context.Context, budgetID uuid.UUID, before *model.Transaction, after model.Transaction) error {
	var gaining []uuid.UUID
	for account, amount := range moneyByAccount(after) {
		if before != nil {
			held, had := moneyByAccount(*before)[account]
			counted := before.Status != model.TransactionStatusRejected || after.Status == model.TransactionStatusRejected
			if had && counted && samePaise(held, amount) {
				continue
			}
		}
		gaining = append(gaining, account)
	}
	if len(gaining) == 0 {
		return nil
	}
	closed, err := s.accounts.LockClosed(ctx, budgetID, gaining)
	if err != nil {
		return errs.Wrap(errs.CodeAccountLookupFailed, "error checking for closed accounts", err)
	}
	if len(closed) > 0 {
		return accountClosed(closed[0])
	}
	return nil
}

func accountClosed(account model.Account) error {
	return errs.Wrap(errs.CodeInvalidArgument, account.Name+" is closed", ErrAccountClosed)
}

// moneyByAccount is what a transaction adds to its account and, for a transfer,
// to the other one.
func moneyByAccount(txn model.Transaction) map[uuid.UUID]float64 {
	money := map[uuid.UUID]float64{}
	if txn.TransferAccountID != nil {
		money[*txn.TransferAccountID] = -txn.Amount
	}
	if txn.AccountID != nil {
		money[*txn.AccountID] = txn.Amount
	}
	return money
}

// isBudgetAccount reports whether money in an account of this type is
// budgeted. Everything else (assets, liabilities, loans) is a tracking account.
func isBudgetAccount(accountType string) bool {
	return accountType == "savings" || accountType == "checking" || accountType == "creditCard"
}

// Both editing and approving a prediction must agree on which accounts can
// take a category. Only the budget side of a transfer to tracking can take one.
func categoryRestriction(account model.Account, transferAccount *model.Account) error {
	if !isBudgetAccount(account.Type) {
		return errs.New(errs.CodeInvalidArgument, "category is not allowed on tracking accounts")
	}
	if transferAccount != nil && isBudgetAccount(transferAccount.Type) {
		return errs.New(errs.CodeInvalidArgument, "category is not allowed for budget transfers")
	}
	return nil
}

// validateCategory refuses a category the transaction's accounts can't have;
// for budget transfers, the category should be nil
func validateCategory(
	categoryID *uuid.UUID,
	inflowCategoryID uuid.UUID,
	account model.Account,
	transferAccount *model.Account,
	amount float64,
) error {
	if categoryID == nil {
		return nil
	}
	if err := categoryRestriction(account, transferAccount); err != nil {
		return err
	}
	if *categoryID == inflowCategoryID && amount < 0 {
		return errs.New(errs.CodeInvalidArgument, "choose a spending category instead of Ready to Assign for an outflow")
	}
	return nil
}

// checkTransaction refuses a category txn can't have.
func (s transactionRules) checkTransaction(
	ctx context.Context,
	budgetId uuid.UUID,
	txn model.Transaction,
	p txnParties,
) error {
	if err := s.checkCategory(ctx, budgetId, txn.CategoryID); err != nil {
		return err
	}
	return validateCategory(txn.CategoryID, p.budget.Metadata.InflowCategoryID, *p.account, p.transferAccount, txn.Amount)
}

// checkCategory refuses a category that isn't a live category of this budget.
// The foreign key alone accepts any budget's category.
func (s transactionRules) checkCategory(ctx context.Context, budgetId uuid.UUID, categoryID *uuid.UUID) error {
	if categoryID == nil {
		return nil
	}
	_, err := s.category(ctx, budgetId, *categoryID)
	return err
}

func (s transactionRules) category(ctx context.Context, budgetId, id uuid.UUID) (*model.Category, error) {
	category, err := s.categories.GetByIdSimplified(ctx, budgetId, id)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, errs.New(errs.CodeInvalidArgument, "category %v is not in this budget", id)
	}
	if err != nil {
		return nil, errs.Wrap(errs.CodeCategoryLookupFailed, "error getting category", err)
	}
	return category, nil
}
