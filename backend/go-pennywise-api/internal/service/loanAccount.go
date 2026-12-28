package service

import (
	"context"
	"errors"
	"math"
	"strings"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

type LoanAccounts struct {
	Accounts   repository.AccountRepository
	Payees     repository.PayeesRepository
	Tx         repository.DBTxn
	Groups     CategoryGroupService
	Categories CategoryService
	Metadata   LoanMetadataService
}

type NewLoan struct {
	RequestID string             `json:"requestId"`
	Name      string             `json:"name"`
	Type      string             `json:"type"`
	Bank      string             `json:"bank"`
	Suffix    string             `json:"suffix"`
	Metadata  model.LoanMetadata `json:"metadata"`
}

type LoanAccount struct {
	Account  *model.Account      `json:"account"`
	Metadata *model.LoanMetadata `json:"metadata"`
}

var (
	ErrInvalidLoan      = errors.New("enter a loan type, amount borrowed, interest rate, first EMI date and payment")
	ErrLoanAlreadySaved = errors.New("this loan has already been saved with different details. Open it in Loans to edit it")
)

// Create saves the account, its transfer payee, payment category and terms
// together. The account primary key reserves one ID per draft in this budget,
// even if a retry arrives while the first request is still committing.
func (s LoanAccounts) Create(ctx context.Context, in NewLoan) (LoanAccount, error) {
	terms := in.Metadata
	if len(in.RequestID) < 16 || len(in.RequestID) > 128 || terms.FirstPaymentDate == nil ||
		!validMoney(terms.OriginalBalance) || !validMoney(terms.MonthlyPayment) ||
		terms.OriginalBalance >= 1e10 || terms.MonthlyPayment >= 1e10 ||
		terms.InterestRate < 0 || terms.InterestRate >= 1000 || math.Round(terms.InterestRate*1000)/1000 != terms.InterestRate {
		return LoanAccount{}, ErrInvalidLoan
	}
	switch in.Type {
	case "loan", "mortgage", "autoLoan", "studentLoan", "personalLoan", "medicalDebt":
	default:
		return LoanAccount{}, ErrInvalidLoan
	}
	budget := utils.MustBudgetID(ctx)
	account := model.Account{
		ID:   uuid.NewSHA1(budget, []byte("loan:"+in.RequestID)),
		Name: strings.TrimSpace(in.Name), Type: in.Type,
		Bank: strings.ToLower(strings.TrimSpace(in.Bank)), Suffix: strings.TrimSpace(in.Suffix),
	}
	accounts := accountService{repo: s.Accounts, payeeRepo: s.Payees, dbTxn: s.Tx}
	var result LoanAccount
	err := s.Tx.Do(ctx, func(ctx context.Context) error {
		var err error
		result.Account, err = accounts.create(ctx, account)
		if err != nil {
			return err
		}
		group, err := s.Groups.Create(ctx, model.CategoryGroup{Name: account.Name + ": Loan"})
		if err != nil {
			return err
		}
		category, err := s.Categories.Create(ctx, model.Category{Name: "Loan Payment", CategoryGroupID: group.ID})
		if err != nil {
			return err
		}
		terms.AccountID, terms.CategoryID = account.ID, &category.ID
		result.Metadata, err = s.Metadata.Create(ctx, terms)
		return err
	})
	if err == nil {
		return result, nil
	}

	// The first commit may have succeeded without a response. A replay can
	// hit either the primary key or the optional suffix check. Never attach
	// terms to an existing account by guessing from its name or suffix.
	saved, readErr := s.Accounts.GetById(ctx, budget, account.ID)
	if readErr != nil {
		return LoanAccount{}, err
	}
	current, readErr := s.Metadata.GetByAccountId(ctx, account.ID)
	if readErr != nil {
		return LoanAccount{}, readErr
	}
	sameDate := func(a, b *string) bool { return a == b || a != nil && b != nil && *a == *b }
	if saved.Name != account.Name || saved.Type != account.Type || saved.Bank != account.Bank || saved.Suffix != account.Suffix ||
		current.OriginalBalance != terms.OriginalBalance || current.InterestRate != terms.InterestRate ||
		current.MonthlyPayment != terms.MonthlyPayment || current.LoanStartDate != terms.LoanStartDate ||
		!sameDate(current.FirstPaymentDate, terms.FirstPaymentDate) || !sameDate(current.PaymentsFrom, terms.PaymentsFrom) ||
		current.InterestByMonth != terms.InterestByMonth || current.AccountNumber != strings.TrimSpace(terms.AccountNumber) {
		return LoanAccount{}, ErrLoanAlreadySaved
	}
	return LoanAccount{Account: saved, Metadata: current}, nil
}
