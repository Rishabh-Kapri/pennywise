package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	utils "github.com/Rishabh-Kapri/pennywise/backend/shared/utils"

	"github.com/google/uuid"
)

// ErrAccountNotEmpty: an account can't close while it holds money or a
// recurring rule still posts to it.
var (
	ErrLoanSettled    = fmt.Errorf("%w: this loan is settled, so reopen it under Loans", ErrAccountState)
	ErrLoanNotSettled = fmt.Errorf("%w: settle this loan under Loans to close it", ErrAccountState)
	ErrAccountState   = errors.New("can't change this account")
)

var ErrAccountNotEmpty = errors.New("move the money out and pause or delete its recurring transactions before closing this account")

type AccountService interface {
	GetAll(ctx context.Context) ([]model.Account, error)
	Search(ctx context.Context, query string) ([]model.Account, error)
	Create(ctx context.Context, account model.Account) (*model.Account, error)
	Update(ctx context.Context, id uuid.UUID, account model.Account) (*model.Account, error)
}

type accountService struct {
	repo      repository.AccountRepository
	payeeRepo repository.PayeesRepository
	dbTxn     repository.DBTxn
}

func NewAccountService(r repository.AccountRepository, payeeRepo repository.PayeesRepository, dbTxn repository.DBTxn) AccountService {
	return &accountService{dbTxn: dbTxn, repo: r, payeeRepo: payeeRepo}
}

func (s *accountService) GetAll(ctx context.Context) ([]model.Account, error) {
	budgetId := utils.MustBudgetID(ctx)
	return s.repo.GetAll(ctx, budgetId)
}

func (s *accountService) Search(ctx context.Context, query string) ([]model.Account, error) {
	budgetId := utils.MustBudgetID(ctx)
	return s.repo.Search(ctx, budgetId, query)
}

// validAccountTypes mirrors the account types the clients offer.
var validAccountTypes = map[string]bool{
	"checking": true, "savings": true, "creditCard": true,
	"asset": true, "liability": true,
	"loan": true, "mortgage": true, "autoLoan": true,
	"studentLoan": true, "personalLoan": true, "medicalDebt": true,
}

func (s *accountService) Create(ctx context.Context, account model.Account) (*model.Account, error) {
	account.ID = uuid.Nil // Only a server-generated ID can reserve an account.
	return s.create(ctx, account)
}

func (s *accountService) create(ctx context.Context, account model.Account) (*model.Account, error) {
	account.Name = strings.TrimSpace(account.Name)
	if account.Name == "" {
		return nil, errors.New("account name is required")
	}
	if !validAccountTypes[account.Type] {
		return nil, errors.New("invalid account type: " + account.Type)
	}
	if account.BudgetStartDate != nil || account.BudgetOpeningBalance != nil {
		if account.BudgetStartDate == nil || account.BudgetOpeningBalance == nil || (account.Type != "checking" && account.Type != "savings" && account.Type != "creditCard") {
			return nil, errors.New("a budget account requires both a start date and an opening balance")
		}
		day, err := time.Parse(time.DateOnly, *account.BudgetStartDate)
		if err != nil || day.Year() < 1 {
			return nil, errors.New("invalid budget start date")
		}
		amount := *account.BudgetOpeningBalance
		if math.Abs(amount) >= 1e16 || math.Round(amount*100)/100 != amount {
			return nil, errors.New("invalid opening balance")
		}
	}
	account.Bank = strings.ToLower(strings.TrimSpace(account.Bank))
	account.Suffix = strings.TrimSpace(account.Suffix)

	budgetId := utils.MustBudgetID(ctx)
	account.BudgetID = budgetId
	if err := s.checkSuffix(ctx, budgetId, uuid.Nil, account.Suffix); err != nil {
		return nil, err
	}

	var createdAcc *model.Account
	err := s.dbTxn.Do(ctx, func(ctx context.Context) error {
		// 1. create account
		acc, err := s.repo.Create(ctx, account)
		if err != nil {
			return errs.Wrap(errs.CodeAccountCreateFailed, "error creating account", err)
		}
		createdAcc = acc

		// 2. create transfer payee for the account
		transferPayee := model.Payee{
			Name:              "Transfer : " + account.Name,
			BudgetID:          budgetId,
			TransferAccountID: &createdAcc.ID,
		}
		createdPayee, err := s.payeeRepo.Create(ctx, transferPayee)
		if err != nil {
			return errs.Wrap(errs.CodeAccountCreateFailed, "error creating transfer payee", err)
		}

		// 3. update account with transfer payee id
		err = s.repo.UpdateTransferPayee(ctx, createdAcc.ID, createdPayee.ID)
		if err != nil {
			return errs.Wrap(errs.CodeAccountCreateFailed, "error updating transfer payee", err)
		}

		return nil
	})
	if err != nil {
		return nil, err
	}
	return createdAcc, nil
}

// checkSuffix validates an account's last-digits suffix: 2-6 digits, and not
// already used by another account in the budget (statement emails are matched
// to accounts by it). An empty suffix is fine.
func (s *accountService) checkSuffix(ctx context.Context, budgetId, selfId uuid.UUID, suffix string) error {
	if suffix == "" {
		return nil
	}
	if len(suffix) < 2 || len(suffix) > 6 || strings.Trim(suffix, "0123456789") != "" {
		return errors.New("account suffix must be 2-6 digits")
	}
	existing, err := s.repo.GetBySuffix(ctx, budgetId, suffix)
	if errors.Is(err, repository.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if existing != nil && existing.ID != selfId {
		return errors.New("another account already uses suffix " + suffix)
	}
	return nil
}

// Update edits an account's name, bank, suffix and closed flag. The type is
// fixed once created. Renaming also renames its transfer payee.
func (s *accountService) Update(ctx context.Context, id uuid.UUID, account model.Account) (*model.Account, error) {
	account.Name = strings.TrimSpace(account.Name)
	if account.Name == "" {
		return nil, errors.New("account name is required")
	}
	account.Bank = strings.ToLower(strings.TrimSpace(account.Bank))
	account.Suffix = strings.TrimSpace(account.Suffix)

	budgetId := utils.MustBudgetID(ctx)
	if err := s.checkSuffix(ctx, budgetId, id, account.Suffix); err != nil {
		return nil, err
	}

	var updated *model.Account
	var renamedFrom string
	err := s.dbTxn.Do(ctx, func(ctx context.Context) error {
		current, err := s.repo.GetById(ctx, budgetId, id)
		if err != nil {
			return errors.New("account not found")
		}
		renamedFrom = current.Name
		updated, err = s.repo.Update(ctx, budgetId, id, account)
		if errors.Is(err, repository.ErrInUse) {
			if !account.Closed {
				return ErrLoanSettled
			}
			if strings.Contains(strings.ToLower(current.Type), "loan") || current.Type == "mortgage" {
				return ErrLoanNotSettled
			}
			return ErrAccountNotEmpty
		}
		if err != nil {
			return err
		}
		// Same transaction: the payee's name never disagrees with the account's.
		if updated.TransferPayeeID != nil && renamedFrom != updated.Name {
			err := s.payeeRepo.Update(ctx, budgetId, *updated.TransferPayeeID, model.Payee{Name: "Transfer : " + updated.Name})
			if err != nil {
				return errs.Wrap(errs.CodeAccountCreateFailed, "the account's transfer payee could not be renamed", err)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}
