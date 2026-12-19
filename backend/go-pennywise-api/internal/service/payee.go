package service

import (
	"context"
	"errors"
	"fmt"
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
	GetRules(ctx context.Context, id uuid.UUID) ([]model.PayeeRuleDetails, error)
	CreateRule(ctx context.Context, id uuid.UUID, payeeRule model.PayeeRule) error
	UpdateRule(ctx context.Context, id uuid.UUID, ruleId uuid.UUID, payeeRule model.PayeeRule) error
	DeleteRule(ctx context.Context, ruleId uuid.UUID) error
	Create(ctx context.Context, payee model.Payee) (*model.Payee, error)
	DeleteById(ctx context.Context, id uuid.UUID) error
	Update(ctx context.Context, id uuid.UUID, payee model.Payee) error
	GetStats(ctx context.Context) ([]model.PayeeStats, error)
	GetAllRules(ctx context.Context) ([]model.PayeeRuleDetails, error)
	Merge(ctx context.Context, req model.PayeeMergeRequest) (*model.PayeeMergeResult, error)
}

var (
	ErrPayeeNotFound     = errors.New("payee not found")
	ErrTransferPayee     = errors.New("transfer payees belong to an account and can't be merged, renamed, deleted or given rules")
	ErrInvalidPayeeMerge = errors.New("pick a target and at least one other payee to merge")
	// ErrPayeeInUse: transactions or recurring rules still use the payee.
	ErrPayeeInUse        = errors.New("this payee is still used by transactions or recurring rules; merge it into another payee instead")
	ErrPayeeNameRequired = errors.New("payee name is required")
)

type payeeService struct {
	repo          repository.PayeesRepository
	payeeRuleRepo repository.PayeeRuleRepository
	dbTxn         repository.DBTxn
}

func NewPayeeService(repo repository.PayeesRepository, payeeRuleRepo repository.PayeeRuleRepository, dbTxn repository.DBTxn) PayeeService {
	return &payeeService{dbTxn: dbTxn, repo: repo, payeeRuleRepo: payeeRuleRepo}
}

func (s *payeeService) GetAll(ctx context.Context) ([]model.Payee, error) {
	budgetId := utils.MustBudgetID(ctx)
	return s.repo.GetAll(ctx, budgetId)
}

func (s *payeeService) Search(ctx context.Context, query string) ([]model.Payee, error) {
	budgetId := utils.MustBudgetID(ctx)
	return s.repo.Search(ctx, budgetId, query)
}

func (s *payeeService) GetById(ctx context.Context, id uuid.UUID) (*model.Payee, error) {
	budgetId := utils.MustBudgetID(ctx)
	return s.repo.GetById(ctx, budgetId, id)
}

func (s *payeeService) GetRules(ctx context.Context, id uuid.UUID) ([]model.PayeeRuleDetails, error) {
	budgetId := utils.MustBudgetID(ctx)
	return s.payeeRuleRepo.FindByPayeeID(ctx, budgetId, id)
}

func (s *payeeService) CreateRule(ctx context.Context, id uuid.UUID, payeeRule model.PayeeRule) error {
	budgetId := utils.MustBudgetID(ctx)
	payeeRule.BudgetID = budgetId
	payeeRule.PayeeID = id
	if payeeRule.MatchType == "" {
		payeeRule.MatchType = "EXACT"
	}
	if err := s.checkRulePayee(ctx, budgetId, id); err != nil {
		return err
	}
	return s.payeeRuleRepo.CreatePayeeRule(ctx, payeeRule)
}

// checkRulePayee: a rule's payee is a live, ordinary payee of the budget. A
// rule naming a deleted or transfer payee would make every matching email
// fail or file it as a transfer.
func (s *payeeService) checkRulePayee(ctx context.Context, budgetId, payeeId uuid.UUID) error {
	payee, err := s.repo.GetById(ctx, budgetId, payeeId)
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

func (s *payeeService) UpdateRule(ctx context.Context, id uuid.UUID, ruleId uuid.UUID, payeeRule model.PayeeRule) error {
	budgetId := utils.MustBudgetID(ctx)
	payeeRule.BudgetID = budgetId
	payeeRule.PayeeID = id
	if payeeRule.MatchType == "" {
		payeeRule.MatchType = "EXACT"
	}
	if err := s.checkRulePayee(ctx, budgetId, id); err != nil {
		return err
	}
	return s.payeeRuleRepo.Update(ctx, budgetId, ruleId, payeeRule)
}

func (s *payeeService) DeleteRule(ctx context.Context, ruleId uuid.UUID) error {
	budgetId := utils.MustBudgetID(ctx)
	return s.payeeRuleRepo.DeleteByID(ctx, budgetId, ruleId)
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
	payee, err := s.repo.GetById(ctx, budgetId, id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return ErrPayeeNotFound
		}
		return err
	}
	if payee.TransferAccountID != nil {
		return ErrTransferPayee
	}
	err = s.repo.DeleteById(ctx, budgetId, id)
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
	current, err := s.repo.GetById(ctx, budgetId, id)
	if errors.Is(err, repository.ErrNotFound) {
		return ErrPayeeNotFound
	}
	if err != nil {
		return err
	}
	if current.TransferAccountID != nil {
		return ErrTransferPayee
	}
	return s.repo.Update(ctx, budgetId, id, payee)
}

func (s *payeeService) GetStats(ctx context.Context) ([]model.PayeeStats, error) {
	budgetId := utils.MustBudgetID(ctx)
	return s.repo.GetStats(ctx, budgetId)
}

func (s *payeeService) GetAllRules(ctx context.Context) ([]model.PayeeRuleDetails, error) {
	budgetId := utils.MustBudgetID(ctx)
	return s.payeeRuleRepo.GetAll(ctx, budgetId)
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
		for _, id := range append([]uuid.UUID{req.TargetID}, sourceIds...) {
			payee, err := s.repo.GetById(ctx, budgetId, id)
			if err != nil {
				if errors.Is(err, repository.ErrNotFound) {
					return fmt.Errorf("%w: %s", ErrPayeeNotFound, id)
				}
				return err
			}
			if payee.TransferAccountID != nil {
				return ErrTransferPayee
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
