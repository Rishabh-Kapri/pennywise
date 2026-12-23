package postgres

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestPlanGoals(t *testing.T) {
	ctx := context.Background()
	m := newMoneyBudget(t)
	repo, audit := NewPlanGoalRepository(m.pool), NewAudit(m.pool)
	save := func(g model.PlanGoal, create bool) error {
		op := model.AuditOperation{ID: uuid.New(), BudgetID: m.budgetID, Kind: "ADD_GOAL"}
		return audit.Do(ctx, op, func(ctx context.Context) error { return repo.SavePlanGoal(ctx, op, g, create) })
	}
	_, err := m.pool.Exec(ctx, `INSERT INTO transactions(id,budget_id,account_id,date,amount,status,category_id) VALUES($1,$2,$3,'2026-01-20',-1500,'APPROVED',$4),($5,$2,$3,'2025-12-20',-99,'APPROVED',$4)`, uuid.New(), m.budgetID, m.checking, m.categories[0], uuid.New())
	require.NoError(t, err)
	trip := model.PlanGoal{ID: uuid.New(), Name: "Trip", Kind: "spend", StartMonth: "2026-01", Deadline: "2027-01", Funds: []model.GoalFund{{CategoryID: m.categories[0], Target: 5000}, {CategoryID: m.categories[1], Target: 700}}}
	require.NoError(t, save(trip, true))
	list, err := repo.PlanGoals(ctx, m.budgetID)
	require.NoError(t, err)
	require.Len(t, list, 1)
	trip.Funds[0].Spent = 1500
	trip.Expenses = []uuid.UUID{}
	require.Equal(t, trip, list[0])

	fund := model.PlanGoal{ID: uuid.New(), Name: "Safety", Kind: "emergency", Months: 6, Scope: "essentials", StartMonth: "2026-01", Expenses: []uuid.UUID{m.categories[0]}, Funds: []model.GoalFund{{CategoryID: m.categories[1]}}}
	require.ErrorIs(t, save(fund, true), repository.ErrAuditConflict, "one category can't hold two goals' money")
	fund.Funds[0].CategoryID = m.categories[2]
	require.NoError(t, save(fund, true))
	fund.Funds[0].CategoryID = uuid.New()
	require.ErrorIs(t, save(fund, false), repository.ErrNotFound)
	loan := model.PlanGoal{ID: uuid.New(), Name: "Home", Kind: "loan", StartMonth: "2026-01", Deadline: "2030-01", LoanID: &m.checking}
	require.ErrorIs(t, save(loan, true), repository.ErrNotFound, "only a loan can be paid off")

	op := model.AuditOperation{ID: uuid.New(), BudgetID: uuid.New(), Kind: "DELETE_GOAL"}
	require.ErrorIs(t, repo.DeletePlanGoal(ctx, op, trip.ID), repository.ErrNotFound, "another budget's goal")
	op = model.AuditOperation{ID: uuid.New(), BudgetID: m.budgetID, Kind: "DELETE_GOAL"}
	require.NoError(t, audit.Do(ctx, op, func(ctx context.Context) error { return repo.DeletePlanGoal(ctx, op, trip.ID) }))
	list, err = repo.PlanGoals(ctx, m.budgetID)
	require.NoError(t, err)
	require.Len(t, list, 1)
}
