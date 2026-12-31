package postgres

import (
	"context"
	"slices"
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
	mustExec(t, m.pool, `INSERT INTO transactions(id,budget_id,account_id,date,amount,status,category_id) VALUES($1,$2,$3,'2026-01-20',-1500,'APPROVED',$4),($5,$2,$3,'2025-12-20',-99,'APPROVED',$4)`, uuid.New(), m.budgetID, m.checking, m.categories[0], uuid.New())
	about := "Goa"
	trip := model.PlanGoal{ID: uuid.New(), Name: "Trip", Description: &about, Amount: 5700, Kind: "spend", StartMonth: "2026-01", Deadline: "2027-01", Funds: []model.GoalFund{{CategoryID: m.categories[0], Target: 5000}, {CategoryID: m.categories[1], Target: 700}}}
	require.NoError(t, save(trip, true))
	list, err := repo.PlanGoals(ctx, m.budgetID, "2026-06-15")
	require.NoError(t, err)
	require.Len(t, list, 1)
	trip.Funds[0].Spent = 1500
	trip.Expenses, trip.Accounts = []uuid.UUID{}, []model.GoalAccount{}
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
	list, err = repo.PlanGoals(ctx, m.budgetID, "2026-06-15")
	require.NoError(t, err)
	require.Len(t, list, 1)

	// Two accounts, one goal each. Moving money in isn't spending it, and a
	// move between them isn't new money.
	tracked, second := uuid.New(), uuid.New()
	mustExec(t, m.pool, `INSERT INTO accounts(id,budget_id,name,type,closed) VALUES($1,$3,'Emergency','asset',false),($2,$3,'Deposit','asset',false)`, tracked, second, m.budgetID)
	entry := func(account uuid.UUID, on string, amount float64, category, other *uuid.UUID) {
		mustExec(t, m.pool, `INSERT INTO transactions(id,budget_id,account_id,date,amount,status,category_id,transfer_account_id) VALUES($1,$2,$3,$4,$5,'APPROVED',$6,$7)`,
			uuid.New(), m.budgetID, account, on, amount, category, other)
	}
	fund.Funds[0].CategoryID = m.categories[2]
	entry(m.checking, "2026-05-02", -900, &m.categories[2], &tracked)
	entry(tracked, "2026-05-02", 900, nil, &m.checking)
	entry(m.checking, "2026-06-02", -300, &m.categories[2], &tracked)
	entry(tracked, "2026-06-02", 300, nil, &m.checking)
	entry(tracked, "2026-06-03", -200, nil, &second)
	entry(second, "2026-06-03", 200, nil, &tracked)
	entry(m.checking, "2026-06-04", -40, &m.categories[2], nil)
	fund.Accounts = []model.GoalAccount{{AccountID: tracked}, {AccountID: second}}
	fund.Months, fund.Amount = 0, 400000
	require.NoError(t, save(fund, false))
	list, err = repo.PlanGoals(ctx, m.budgetID, "2026-06-15")
	require.NoError(t, err)
	require.Equal(t, []model.GoalAccount{{AccountID: second}, {AccountID: tracked, Moved: 300, Pace: 300}}, list[0].Accounts)
	require.Equal(t, 40., list[0].Funds[0].Spent)
	require.Equal(t, 400000., list[0].Amount)
	require.Nil(t, list[0].CameFrom, "its own category isn't news")

	fund.Accounts, fund.Description = nil, nil // an app that knows neither
	require.NoError(t, save(fund, false))
	list, err = repo.PlanGoals(ctx, m.budgetID, "2026-06-15")
	require.NoError(t, err)
	require.Len(t, list[0].Accounts, 2)

	// Money straight into the category counts; money back from the account doesn't.
	require.NoError(t, NewCategoryGoalRepository(m.pool).Upsert(ctx, m.budgetID, m.categories[2], model.CategoryGoal{Type: model.GoalTypeMonthlyFunding, Target: 500, CreationMonth: "2026-06"}))
	entry(m.checking, "2026-06-05", 70, &m.categories[2], nil)
	entry(m.checking, "2026-06-06", 30, &m.categories[2], &tracked)
	category, err := NewCategoryRepository(m.pool).GetAll(ctx, m.budgetID)
	require.NoError(t, err)
	at := slices.IndexFunc(category, func(c model.Category) bool { return c.ID == m.categories[2] })
	require.Equal(t, map[string]float64{"2026-06": 70}, category[at].Received)
	groups, err := NewCategoryGroupRepository(m.pool).GetAll(ctx, m.budgetID)
	require.NoError(t, err)
	require.True(t, slices.ContainsFunc(groups, func(g model.CategoryGroup) bool {
		return slices.ContainsFunc(g.Categories, func(c model.Category) bool { return c.Received["2026-06"] == 70 })
	}))
	base, err := NewForecastRepository(m.pool).ForecastBase(ctx, m.budgetID, "2026-06-15")
	require.NoError(t, err)
	at = slices.IndexFunc(base.Categories, func(c model.PlanCategory) bool { return c.ID == m.categories[2] })
	require.Equal(t, 70., base.Categories[at].Received)
	require.Equal(t, []float64{900, 900}, []float64{base.Categories[at].Usual, base.Categories[at].Invested}, "all of it went to the deposit")
	mustExec(t, m.pool, `DELETE FROM transactions WHERE date>='2026-06-05' AND budget_id=$1`, m.budgetID)

	fund.Funds = nil
	require.NoError(t, save(fund, false))
	list, err = repo.PlanGoals(ctx, m.budgetID, "2026-06-15")
	require.NoError(t, err)
	require.Equal(t, m.categories[2], *list[0].CameFrom)

	other := model.PlanGoal{ID: uuid.New(), Name: "Car", Kind: "spend", Amount: 10, StartMonth: "2026-06", Accounts: []model.GoalAccount{{AccountID: tracked}}}
	require.ErrorIs(t, save(other, true), repository.ErrAuditConflict, "an account belongs to one goal")
	other.Accounts[0].AccountID = uuid.New()
	require.ErrorIs(t, save(other, true), repository.ErrNotFound)

	months, err := NewForecastRepository(m.pool).HealthMonths(ctx, m.budgetID, nil, []uuid.UUID{tracked, second}, "2026-05", "2026-06")
	require.NoError(t, err)
	require.Equal(t, []float64{900, 1200}, []float64{months[0].Fund, months[1].Fund})
	usage, err := NewAccountRemoval(m.pool).Usage(ctx, m.budgetID, tracked)
	require.NoError(t, err)
	require.True(t, slices.ContainsFunc(usage.InUse, func(u model.AccountUse) bool { return u.Kind == "goals" }))
}
