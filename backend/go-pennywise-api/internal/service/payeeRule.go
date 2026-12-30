package service

import (
	"context"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// PayeeRules say which payee a bank's text means.
type PayeeRules struct {
	Repo    repository.PayeeRuleRepository
	Payees  repository.PayeesRepository
	Budgets repository.BudgetRepository
}

func (s PayeeRules) GetRules(ctx context.Context, id uuid.UUID) ([]model.PayeeRuleDetails, error) {
	return s.Repo.FindByPayeeID(ctx, utils.MustBudgetID(ctx), id)
}

// checkPayee refuses a payee that can't have rules.
func (s PayeeRules) checkPayee(ctx context.Context, budgetId, payeeId uuid.UUID) error {
	if err := checkOrdinaryPayee(ctx, s.Payees, budgetId, payeeId); err != nil {
		return err
	}
	return checkNotStartingBalance(ctx, s.Budgets, budgetId, payeeId)
}

func (s PayeeRules) CreateRule(ctx context.Context, id uuid.UUID, payeeRule model.PayeeRule) error {
	budgetId := utils.MustBudgetID(ctx)
	payeeRule.BudgetID = budgetId
	payeeRule.PayeeID = id
	if payeeRule.MatchType == "" {
		payeeRule.MatchType = "EXACT"
	}
	if err := s.checkPayee(ctx, budgetId, id); err != nil {
		return err
	}
	return s.Repo.CreatePayeeRule(ctx, payeeRule)
}

func (s PayeeRules) UpdateRule(ctx context.Context, id uuid.UUID, ruleId uuid.UUID, payeeRule model.PayeeRule) error {
	budgetId := utils.MustBudgetID(ctx)
	payeeRule.BudgetID = budgetId
	payeeRule.PayeeID = id
	if payeeRule.MatchType == "" {
		payeeRule.MatchType = "EXACT"
	}
	if err := s.checkPayee(ctx, budgetId, id); err != nil {
		return err
	}
	return s.Repo.Update(ctx, budgetId, ruleId, payeeRule)
}

func (s PayeeRules) DeleteRule(ctx context.Context, ruleId uuid.UUID) error {
	return s.Repo.DeleteByID(ctx, utils.MustBudgetID(ctx), ruleId)
}

func (s PayeeRules) GetAllRules(ctx context.Context) ([]model.PayeeRuleDetails, error) {
	return s.Repo.GetAll(ctx, utils.MustBudgetID(ctx))
}
