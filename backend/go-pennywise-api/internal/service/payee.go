package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	utils "github.com/Rishabh-Kapri/pennywise/backend/shared/utils"

	"github.com/google/uuid"
)

type PayeeService interface {
	GetAll(ctx context.Context) ([]model.Payee, error)
	Search(ctx context.Context, query string) ([]model.Payee, error)
	GetById(ctx context.Context, id uuid.UUID) (*model.Payee, error)
	Create(ctx context.Context, payee model.Payee) (*model.Payee, error)
	DeleteById(ctx context.Context, id uuid.UUID) error
	Update(ctx context.Context, id uuid.UUID, payee model.Payee) error
	GetStats(ctx context.Context) ([]model.PayeeStats, error)
	Merge(ctx context.Context, req model.PayeeMergeRequest) (*model.PayeeMergeResult, error)
}

var (
	ErrPayeeNotFound = errors.New("payee not found")
	ErrTransferPayee = errors.New("transfer payees belong to an account and can't be merged, renamed, deleted or given rules")
	// ErrStartingBalancePayee: reports tell opening balances from income by this payee.
	ErrStartingBalancePayee = errors.New("the starting balance payee marks opening balances and can't be merged, deleted or given rules")
	ErrInvalidPayeeMerge    = errors.New("pick a target and at least one other payee to merge")
	// ErrPayeeInUse: transactions or recurring rules still use the payee.
	ErrPayeeInUse        = errors.New("this payee is still used by transactions or recurring rules; merge it into another payee instead")
	ErrPayeeNameRequired = errors.New("payee name is required")
)

type payeeService struct {
	repo    repository.PayeesRepository
	budgets repository.BudgetRepository
	dbTxn   repository.DBTxn
}

func NewPayeeService(
	repo repository.PayeesRepository,
	budgets repository.BudgetRepository,
	dbTxn repository.DBTxn,
) PayeeService {
	return &payeeService{dbTxn: dbTxn, budgets: budgets, repo: repo}
}

func (s *payeeService) GetAll(ctx context.Context) ([]model.Payee, error) {
	return s.repo.GetAll(ctx, utils.MustBudgetID(ctx))
}

func (s *payeeService) Search(ctx context.Context, query string) ([]model.Payee, error) {
	return s.repo.Search(ctx, utils.MustBudgetID(ctx), query)
}

func (s *payeeService) GetById(ctx context.Context, id uuid.UUID) (*model.Payee, error) {
	return s.repo.GetById(ctx, utils.MustBudgetID(ctx), id)
}

// checkOrdinaryPayee refuses a payee that isn't in the budget, or that belongs to an
// account. A rule naming one would make every matching email fail or file it
// as a transfer.
func checkOrdinaryPayee(ctx context.Context, payees repository.PayeesRepository, budgetId, payeeId uuid.UUID) error {
	payee, err := payees.GetById(ctx, budgetId, payeeId)
	if errors.Is(err, repository.ErrNotFound) {
		return ErrPayeeNotFound
	}
	if err != nil {
		return err
	}
	if payee.TransferAccountID != nil {
		return ErrTransferPayee
	}
	return nil
}

// checkNotStartingBalance refuses the budget's starting balance payee. Reports
// find opening balances by its ID, so other payments must not move onto it, nor
// its own away from it. Renaming it is fine. Older budgets may not have one.
func checkNotStartingBalance(
	ctx context.Context,
	budgets repository.BudgetRepository,
	budgetId uuid.UUID,
	payeeIds ...uuid.UUID,
) error {
	budget, err := budgets.GetById(ctx, budgetId)
	if err != nil {
		return err
	}
	startingId := budget.Metadata.StartingBalPayeeID
	if startingId != uuid.Nil && slices.Contains(payeeIds, startingId) {
		return ErrStartingBalancePayee
	}
	return nil
}

// Create joins the caller's transaction when ctx carries one (repository.DBTxn).
// It makes ordinary payees only: transfer payees are made with their account.
func (s *payeeService) Create(ctx context.Context, payee model.Payee) (*model.Payee, error) {
	budgetId := utils.MustBudgetID(ctx)
	payee.BudgetID = budgetId
	payee.TransferAccountID = nil
	payee.Name = strings.TrimSpace(payee.Name)
	if payee.Name == "" {
		return nil, ErrPayeeNameRequired
	}
	return s.repo.Create(ctx, payee)
}

func (s *payeeService) DeleteById(ctx context.Context, id uuid.UUID) error {
	budgetId := utils.MustBudgetID(ctx)
	if err := checkOrdinaryPayee(ctx, s.repo, budgetId, id); err != nil {
		return err
	}
	if err := checkNotStartingBalance(ctx, s.budgets, budgetId, id); err != nil {
		return err
	}
	err := s.repo.DeleteById(ctx, budgetId, id)
	if errors.Is(err, repository.ErrInUse) {
		return ErrPayeeInUse
	}
	return err
}

// Update renames a payee. A transfer payee's name follows its account, so
// it can't be renamed here.
func (s *payeeService) Update(ctx context.Context, id uuid.UUID, payee model.Payee) error {
	budgetId := utils.MustBudgetID(ctx)
	payee.Name = strings.TrimSpace(payee.Name)
	if payee.Name == "" {
		return ErrPayeeNameRequired
	}
	if err := checkOrdinaryPayee(ctx, s.repo, budgetId, id); err != nil {
		return err
	}
	return s.repo.Update(ctx, budgetId, id, payee)
}

func (s *payeeService) GetStats(ctx context.Context) ([]model.PayeeStats, error) {
	return s.repo.GetStats(ctx, utils.MustBudgetID(ctx))
}

// Merge folds the source payees into the target in one transaction:
// transactions, rules, recurring schedules, learned embeddings and prediction
// history move over, and the sources are deleted.
func (s *payeeService) Merge(ctx context.Context, req model.PayeeMergeRequest) (*model.PayeeMergeResult, error) {
	budgetId := utils.MustBudgetID(ctx)

	seen := map[uuid.UUID]bool{req.TargetID: true}
	sourceIds := make([]uuid.UUID, 0, len(req.SourceIDs))
	for _, id := range req.SourceIDs {
		if id == uuid.Nil || seen[id] {
			continue
		}
		seen[id] = true
		sourceIds = append(sourceIds, id)
	}
	if req.TargetID == uuid.Nil || len(sourceIds) == 0 {
		return nil, ErrInvalidPayeeMerge
	}

	var result *model.PayeeMergeResult
	err := write(ctx, s.dbTxn, "MERGE_PAYEES", func(ctx context.Context) error {
		payeeIds := append([]uuid.UUID{req.TargetID}, sourceIds...)
		if err := checkNotStartingBalance(ctx, s.budgets, budgetId, payeeIds...); err != nil {
			return err
		}
		for _, id := range payeeIds {
			err := checkOrdinaryPayee(ctx, s.repo, budgetId, id)
			if errors.Is(err, ErrPayeeNotFound) {
				return fmt.Errorf("%w: %s", err, id)
			}
			if err != nil {
				return err
			}
		}
		var err error
		result, err = s.repo.Merge(ctx, budgetId, req.TargetID, sourceIds)
		return err
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
