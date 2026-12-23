package service

import (
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func facts(cs ...model.PlanCategory) goalFacts {
	f := goalFacts{month: "2026-06", categories: map[uuid.UUID]model.PlanCategory{}, loans: map[uuid.UUID]loanState{}}
	for _, c := range cs {
		f.categories[c.ID] = c
	}
	return f
}

func TestEmergencyFundTarget(t *testing.T) {
	food := model.PlanCategory{ID: uuid.New(), Name: "Food", Usual: 10000}
	fun := model.PlanCategory{ID: uuid.New(), Name: "Fun", Usual: 5000}
	fund := model.PlanCategory{ID: uuid.New(), Name: "Safety net", Available: 30000, Budgeted: 6000, Pace: 1000}
	f := facts(food, fun, fund)
	home := loanState{LoanOutlook: model.LoanOutlook{ID: uuid.New(), Balance: 100000, EMI: 20000}}
	f.loans[home.ID] = home
	g := model.PlanGoal{Kind: "emergency", Months: 6, Scope: "usual", Deadline: "2027-05", Funds: []model.GoalFund{{CategoryID: fund.ID}}}
	p := f.progress(g)
	require.Equal(t, 35000., p.Baseline, "loan payments don't stop")
	require.Equal(t, 210000., p.Target)
	require.Equal(t, 180000., p.Remaining, "what's saved already counts")
	require.Equal(t, 15500., p.Monthly, "186,000 over 12 months, this one included")
	require.InDelta(t, 0.9, p.Covered, 0.01)
	require.False(t, p.OnTrack)
	require.Equal(t, model.CategoryGoal{Type: "TBD", Target: 210000, TargetMonth: "2027-05", CreationMonth: "2026-06"}, p.Changes[0].To)

	// Approving it puts the goal on track, and there's nothing left to suggest.
	fund.Goal = &p.Changes[0].To
	f.categories[fund.ID] = fund
	p = f.progress(g)
	require.True(t, p.OnTrack)
	require.Empty(t, p.Changes)
	require.Equal(t, "2027-05", p.Projected)

	g.Scope, g.Expenses = "essentials", []uuid.UUID{food.ID}
	require.Equal(t, 30000., f.progress(g).Baseline)
	home.categoryID, food.Usual = &food.ID, 30000 // the EMI is in this category's spending
	f.loans[home.ID], f.categories[food.ID] = home, food
	require.Equal(t, 30000., f.progress(g).Baseline)
}

func TestLoanGoalCountsTheEMIOnce(t *testing.T) {
	emi := uuid.New()
	loan := newLoanState(model.LoanBalanceInput{AccountID: uuid.New(), StartDate: "2026-05-01", OriginalBalance: 1000000, InterestRate: 9, MonthlyPayment: 12668}, "Home", "2026-05", &emi)
	require.Equal(t, "2036-05", loan.Payoff, "ten years at this EMI")
	f := facts(model.PlanCategory{ID: emi, Name: "Home loan", Goal: &model.CategoryGoal{Type: "DEBT", Target: 12668, CreationMonth: "2026-01"}})
	f.loans[loan.ID] = loan
	g := model.PlanGoal{Kind: "loan", LoanID: &loan.ID, Deadline: "2031-05", Funds: []model.GoalFund{{CategoryID: emi}}}
	p := f.progress(g)
	require.False(t, p.OnTrack)
	require.Zero(t, p.Planned, "the EMI isn't extra")
	require.LessOrEqual(t, loan.payoff(p.Monthly), "2031-05")
	require.Greater(t, loan.payoff(p.Monthly-50), "2031-05", "no more than needed")
	require.Equal(t, 12668+p.Monthly, p.Changes[0].To.Target)

	// A higher rate from next year asks for more.
	loan.terms = append(loan.terms, model.LoanTerm{EffectiveOn: "2027-01-01", Amount: 12668, Rate: 11})
	require.Greater(t, loan.extraFor("2031-05"), p.Monthly)

	g.Deadline = "2037-01"
	f.loans[loan.ID] = newLoanState(model.LoanBalanceInput{AccountID: loan.ID, StartDate: "2026-05-01", OriginalBalance: 1000000, InterestRate: 9, MonthlyPayment: 12668}, "Home", "2026-05", &emi)
	p = f.progress(g)
	require.True(t, p.OnTrack)
	require.Empty(t, p.Changes)
}

func TestSpendGoalAcrossCategories(t *testing.T) {
	flights := model.PlanCategory{ID: uuid.New(), Name: "Flights", Available: 5000}
	stay := model.PlanCategory{ID: uuid.New(), Name: "Stay", Available: 8000}
	g := model.PlanGoal{Kind: "spend", Deadline: "2026-08", Funds: []model.GoalFund{{CategoryID: flights.ID, Target: 30000, Spent: 25000}, {CategoryID: stay.ID, Target: 20000}}}
	p := facts(flights, stay).progress(g)
	require.Equal(t, []float64{50000, 25000, 13000, 12000}, []float64{p.Target, p.Spent, p.Saved, p.Remaining})
	require.Equal(t, 4000., p.Monthly)
	require.Equal(t, []float64{5000, 20000}, []float64{p.Changes[0].To.Target, p.Changes[1].To.Target}, "spent money isn't asked for again")
}

func TestCheckGoal(t *testing.T) {
	id := uuid.New()
	fund := []model.GoalFund{{CategoryID: id, Target: 10}}
	for name, g := range map[string]model.PlanGoal{
		"no name":       {Kind: "spend", Funds: fund},
		"no essentials": {Name: "x", Kind: "emergency", Months: 6, Scope: "essentials", Funds: fund},
		"no loan":       {Name: "x", Kind: "loan", Deadline: "2030-01"},
		"twice":         {Name: "x", Kind: "spend", Funds: append(fund, fund...)},
		"no amount":     {Name: "x", Kind: "spend", Funds: []model.GoalFund{{CategoryID: id}}},
		"bad date":      {Name: "x", Kind: "spend", Funds: fund, Deadline: "2030-13"},
	} {
		require.ErrorIs(t, checkGoal(&g, "2026-06"), ErrInvalidPlanGoal, name)
	}
	g := model.PlanGoal{Name: " Trip ", Kind: "spend", Funds: fund, Months: 3, Scope: "usual", LoanID: &id}
	require.NoError(t, checkGoal(&g, "2026-06"))
	require.Equal(t, model.PlanGoal{Name: "Trip", Kind: "spend", Funds: fund, StartMonth: "2026-06"}, g)
}
