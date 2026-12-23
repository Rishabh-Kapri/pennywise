package service

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	utils "github.com/Rishabh-Kapri/pennywise/backend/shared/utils"

	"github.com/google/uuid"
)

type LoanMetadataService interface {
	GetAll(ctx context.Context) ([]model.LoanMetadata, error)
	GetByAccountId(ctx context.Context, accountId uuid.UUID) (*model.LoanMetadata, error)
	Create(ctx context.Context, loan model.LoanMetadata) (*model.LoanMetadata, error)
	Update(ctx context.Context, accountId uuid.UUID, loan model.LoanMetadata) (*model.LoanMetadata, error)
	Delete(ctx context.Context, accountId uuid.UUID) error
}

type loanMetadataService struct {
	repo repository.LoanMetadataRepository
}

func NewLoanMetadataService(r repository.LoanMetadataRepository) LoanMetadataService {
	return &loanMetadataService{repo: r}
}

func (s *loanMetadataService) GetAll(ctx context.Context) ([]model.LoanMetadata, error) {
	budgetId := utils.MustBudgetID(ctx)
	return s.repo.GetAllByBudgetId(ctx, budgetId)
}

func (s *loanMetadataService) GetByAccountId(ctx context.Context, accountId uuid.UUID) (*model.LoanMetadata, error) {
	return s.repo.GetByAccountId(ctx, utils.MustBudgetID(ctx), accountId)
}

var ErrInvalidLoanNumber = errors.New("a loan account number can have up to 40 letters, digits, spaces, dashes and slashes")

var loanNumber = regexp.MustCompile(`^[A-Za-z0-9 /-]{0,40}$`)

var ErrInvalidLoanDates = errors.New("enter valid dates, with the first EMI on or after the day the loan was disbursed")

// checkLoanDates requires full dates once a first EMI is given. Older loans may
// hold a month only, which the schedule still reads.
func checkLoanDates(loan model.LoanMetadata) error {
	if loan.PaymentsFrom != nil {
		if _, err := time.Parse(time.DateOnly, *loan.PaymentsFrom); err != nil {
			return ErrInvalidLoanDates
		}
	}
	if loan.FirstPaymentDate == nil {
		return nil
	}
	start, err := time.Parse(time.DateOnly, loan.LoanStartDate)
	if err != nil {
		return ErrInvalidLoanDates
	}
	first, err := time.Parse(time.DateOnly, *loan.FirstPaymentDate)
	if err != nil || first.Before(start) || start.Year() < 1900 {
		return ErrInvalidLoanDates
	}
	return nil
}

func (s *loanMetadataService) Create(ctx context.Context, loan model.LoanMetadata) (*model.LoanMetadata, error) {
	if err := checkLoanDates(loan); err != nil {
		return nil, err
	}
	loan.AccountNumber = strings.TrimSpace(loan.AccountNumber)
	if !loanNumber.MatchString(loan.AccountNumber) {
		return nil, ErrInvalidLoanNumber
	}
	return s.repo.Create(ctx, utils.MustBudgetID(ctx), loan)
}

func (s *loanMetadataService) Update(
	ctx context.Context,
	accountId uuid.UUID,
	loan model.LoanMetadata,
) (*model.LoanMetadata, error) {
	if err := checkLoanDates(loan); err != nil {
		return nil, err
	}
	loan.AccountNumber = strings.TrimSpace(loan.AccountNumber)
	if !loanNumber.MatchString(loan.AccountNumber) {
		return nil, ErrInvalidLoanNumber
	}
	return s.repo.Update(ctx, utils.MustBudgetID(ctx), accountId, loan)
}

func (s *loanMetadataService) Delete(ctx context.Context, accountId uuid.UUID) error {
	return s.repo.Delete(ctx, utils.MustBudgetID(ctx), accountId)
}
