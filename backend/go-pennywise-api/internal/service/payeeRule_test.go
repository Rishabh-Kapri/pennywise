package service

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

func TestPayeeRules(t *testing.T) {
	budgetID, payeeID, ruleID := uuid.New(), uuid.New(), uuid.New()
	ctx := budgetCtxWith(budgetID)
	payees := &mockPayeeRepo{}
	payees.On("GetById", mock.Anything, budgetID, payeeID).Return(&model.Payee{ID: payeeID}, nil)
	budgets := budgetWithStartingPayee(uuid.New())
	exactRule := mock.MatchedBy(func(r model.PayeeRule) bool {
		return r.MatchType == "EXACT" && r.PayeeID == payeeID && r.BudgetID == budgetID
	})
	runRepoCalls(t, ctx, []repoCall[*mockPayeeRuleRepo]{
		{
			method: "GetAll",
			args:   []any{budgetID},
			answer: []model.PayeeRuleDetails{{MatchString: "AMZN"}},
			call: func(ctx context.Context, repo *mockPayeeRuleRepo) (any, error) {
				return PayeeRules{Repo: repo, Payees: payees, Budgets: budgets}.GetAllRules(ctx)
			},
		},
		{
			method: "FindByPayeeID",
			args:   []any{budgetID, payeeID},
			answer: []model.PayeeRuleDetails{{ID: ruleID}},
			call: func(ctx context.Context, repo *mockPayeeRuleRepo) (any, error) {
				return PayeeRules{Repo: repo, Payees: payees, Budgets: budgets}.GetRules(ctx, payeeID)
			},
		},
		{
			method: "CreatePayeeRule",
			args:   []any{exactRule},
			call: func(ctx context.Context, repo *mockPayeeRuleRepo) (any, error) {
				return nil, PayeeRules{Repo: repo, Payees: payees, Budgets: budgets}.CreateRule(ctx, payeeID, model.PayeeRule{MatchString: "test"})
			},
		},
		{
			method: "Update",
			args:   []any{budgetID, ruleID, exactRule},
			call: func(ctx context.Context, repo *mockPayeeRuleRepo) (any, error) {
				return nil, PayeeRules{Repo: repo, Payees: payees, Budgets: budgets}.UpdateRule(ctx, payeeID, ruleID, model.PayeeRule{MatchString: "test"})
			},
		},
		{
			method: "DeleteByID",
			args:   []any{budgetID, ruleID},
			call: func(ctx context.Context, repo *mockPayeeRuleRepo) (any, error) {
				return nil, PayeeRules{Repo: repo, Payees: payees, Budgets: budgets}.DeleteRule(ctx, ruleID)
			},
		},
	})
}

func TestPayeeRules_RefuseStartingBalancePayee(t *testing.T) {
	budgetID, startingID := uuid.New(), uuid.New()
	ctx := budgetCtxWith(budgetID)
	payees := &mockPayeeRepo{}
	payees.On("GetById", mock.Anything, budgetID, startingID).Return(&model.Payee{ID: startingID}, nil)
	rules := PayeeRules{Repo: &mockPayeeRuleRepo{}, Payees: payees, Budgets: budgetWithStartingPayee(startingID)}

	assert.ErrorIs(t, rules.CreateRule(ctx, startingID, model.PayeeRule{MatchString: "test"}), ErrStartingBalancePayee)
	assert.ErrorIs(t, rules.UpdateRule(ctx, startingID, uuid.New(), model.PayeeRule{MatchString: "test"}), ErrStartingBalancePayee)
}
