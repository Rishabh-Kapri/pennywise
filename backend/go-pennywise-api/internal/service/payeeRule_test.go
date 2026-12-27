package service

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"

	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"
)

func TestPayeeRules(t *testing.T) {
	budgetID, payeeID, ruleID := uuid.New(), uuid.New(), uuid.New()
	ctx := budgetCtxWith(budgetID)
	payees := &mockPayeeRepo{}
	payees.On("GetById", mock.Anything, budgetID, payeeID).Return(&model.Payee{ID: payeeID}, nil)
	exactRule := mock.MatchedBy(func(r model.PayeeRule) bool {
		return r.MatchType == "EXACT" && r.PayeeID == payeeID && r.BudgetID == budgetID
	})
	runRepoCalls(t, ctx, []repoCall[*mockPayeeRuleRepo]{
		{
			method: "GetAll",
			args:   []any{budgetID},
			answer: []model.PayeeRuleDetails{{MatchString: "AMZN"}},
			call: func(ctx context.Context, repo *mockPayeeRuleRepo) (any, error) {
				return PayeeRules{Repo: repo, Payees: payees}.GetAllRules(ctx)
			},
		},
		{
			method: "FindByPayeeID",
			args:   []any{budgetID, payeeID},
			answer: []model.PayeeRuleDetails{{ID: ruleID}},
			call: func(ctx context.Context, repo *mockPayeeRuleRepo) (any, error) {
				return PayeeRules{Repo: repo, Payees: payees}.GetRules(ctx, payeeID)
			},
		},
		{
			method: "CreatePayeeRule",
			args:   []any{exactRule},
			call: func(ctx context.Context, repo *mockPayeeRuleRepo) (any, error) {
				return nil, PayeeRules{Repo: repo, Payees: payees}.CreateRule(ctx, payeeID, model.PayeeRule{MatchString: "test"})
			},
		},
		{
			method: "Update",
			args:   []any{budgetID, ruleID, exactRule},
			call: func(ctx context.Context, repo *mockPayeeRuleRepo) (any, error) {
				return nil, PayeeRules{Repo: repo, Payees: payees}.UpdateRule(ctx, payeeID, ruleID, model.PayeeRule{MatchString: "test"})
			},
		},
		{
			method: "DeleteByID",
			args:   []any{budgetID, ruleID},
			call: func(ctx context.Context, repo *mockPayeeRuleRepo) (any, error) {
				return nil, PayeeRules{Repo: repo, Payees: payees}.DeleteRule(ctx, ruleID)
			},
		},
	})
}
