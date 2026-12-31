package service

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func facts(cs ...model.PlanCategory) goalFacts {
	f := goalFacts{month: "2026-06", categories: map[uuid.UUID]model.PlanCategory{}, accounts: map[uuid.UUID]model.Account{}, loans: map[uuid.UUID]loanState{}}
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
		"half a paisa":  {Name: "x", Kind: "spend", Amount: 1.005},
		"no months":     {Name: "x", Kind: "emergency", Scope: "usual"},
		"account twice": {Name: "x", Kind: "spend", Amount: 5, Accounts: []model.GoalAccount{{AccountID: id}, {AccountID: id}}},
		"bad date":      {Name: "x", Kind: "spend", Funds: fund, Deadline: "2030-13"},
	} {
		require.ErrorIs(t, checkGoal(&g, "2026-06"), ErrInvalidPlanGoal, name)
	}
	g := model.PlanGoal{Name: " Trip ", Kind: "spend", Funds: fund, Months: 3, Scope: "usual", LoanID: &id}
	require.NoError(t, checkGoal(&g, "2026-06"))
	require.Equal(t, model.PlanGoal{Name: "Trip", Kind: "spend", Amount: 10, Funds: fund, StartMonth: "2026-06"}, g, "an older app sends the parts only, and no accounts to change")
}

func TestTypedAmounts(t *testing.T) {
	text := "  Rent and food  "
	g := model.PlanGoal{Name: "Fund", Kind: "emergency", Amount: 400000, Months: 6, Scope: "essentials", Description: &text}
	require.NoError(t, checkGoal(&g, "2026-06"), "no category is needed")
	require.Equal(t, []any{0, "usual", "Rent and food"}, []any{g.Months, g.Scope, *g.Description})

	p := facts(model.PlanCategory{ID: uuid.New(), Usual: 50000}).progress(g)
	require.Equal(t, []float64{400000, 0, 400000, 50000}, []float64{p.Target, p.Saved, p.Remaining, p.Baseline})
	require.False(t, p.OnTrack)
	require.Empty(t, p.Changes)
}

// Money moved to a tracked account leaves its category, and is still saved.
func TestGoalInTrackedAccounts(t *testing.T) {
	fund := model.PlanCategory{ID: uuid.New(), Name: "Safety net", Available: 2000, Budgeted: 10000, Pace: 10000, Usual: 10000}
	food := model.PlanCategory{ID: uuid.New(), Name: "Food", Usual: 40000}
	f := facts(fund, food)
	deposit, second, savings := uuid.New(), uuid.New(), uuid.New()
	f.accounts[deposit] = model.Account{ID: deposit, Name: "Emergency", Type: "asset", Balance: 100000}
	f.accounts[second] = model.Account{ID: second, Name: "Deposit", Type: "asset", Balance: 50000}
	f.accounts[savings] = model.Account{ID: savings, Name: "Savings", Type: "savings", Balance: 30000}
	g := model.PlanGoal{Kind: "emergency", Amount: 400000, Scope: "usual", Deadline: "2027-05", Funds: []model.GoalFund{{CategoryID: fund.ID}},
		Accounts: []model.GoalAccount{{AccountID: deposit, Moved: 8000, Pace: 9000}, {AccountID: second}}}
	p := f.progress(g)
	require.Equal(t, 152000., p.Saved, "both accounts at their value, and what waits in the category")
	require.Equal(t, 40000., p.Baseline, "saving isn't an expense")
	require.Equal(t, 3.8, p.Covered)
	require.Equal(t, 21500., p.Monthly, "258,000 over 12 months: this month's 10,000 is in already, and counts once")
	require.Equal(t, 10000., p.Planned, "assigning and moving are one contribution")
	require.Equal(t, model.GoalTypeMonthlyFunding, p.Changes[0].To.Type, "a balance to keep would be moved away each month")
	require.Equal(t, 21500., p.Changes[0].To.Target)
	require.Equal(t, "Emergency", p.Accounts[0].Name)
	require.Empty(t, g.Accounts[0].Name, "the stored goal is left alone")

	// On its way to the deposit later this month: off the category, not there yet.
	g.Funds[0].Moving = 3000
	require.Equal(t, 155000., f.progress(g).Saved)
	g.Funds[0].Moving = 0

	fund.Goal = &p.Changes[0].To
	f.categories[fund.ID] = fund
	p = f.progress(g)
	require.True(t, p.OnTrack)
	require.Empty(t, p.Changes)

	// Inside the budget, the account and the category hold the same money.
	g.Accounts = append(g.Accounts, model.GoalAccount{AccountID: savings})
	p = f.progress(g)
	require.False(t, p.CategoriesCount)
	require.Equal(t, 180000., p.Saved)

	// Without a category, what goes in decides.
	g.Accounts, g.Funds = []model.GoalAccount{{AccountID: deposit, Moved: 5000, Pace: 9000}}, nil
	p = f.progress(g)
	require.Equal(t, 9000., p.Planned)
	require.Equal(t, "2029-03", p.Projected, "305,000 at 9,000 a month, this month's included")
	require.Empty(t, p.Changes)
}

type noLoans struct{ repository.ReportRepository }

func (noLoans) GetLoanBalanceInputs(context.Context, model.ReportParams) ([]model.LoanBalanceInput, error) {
	return nil, nil
}

// GetAll counts entries of any date. A goal has only what is there today.
func TestGoalCountsTodaysMoney(t *testing.T) {
	budget, pot, deposit, value := uuid.New(), uuid.New(), uuid.New(), 19000.
	ctx := utils.WithBudgetID(context.Background(), budget)
	accounts, loans := &mockAccountRepo{}, &mockLoanMetadataRepo{}
	accounts.On("HeldOn", mock.Anything, budget, "2026-06-15").Return(map[uuid.UUID]float64{pot: 1000, deposit: 1200}, nil)
	loans.On("GetAllByBudgetId", mock.Anything, budget).Return([]model.LoanMetadata{}, nil)
	in := forecastInput{Today: "2026-06-15", Accounts: []model.Account{
		{ID: pot, Name: "Pot", Type: "savings", Balance: 10000}, {ID: deposit, Name: "Deposit", Type: "asset", Balance: 18000, Value: &value}}}
	f, err := PlanGoals{Forecasts: Forecasts{Accounts: accounts}, Reports: noLoans{}, Loans: loans}.facts(ctx, in)
	require.NoError(t, err)
	for id, held := range map[uuid.UUID]float64{pot: 1000, deposit: 1200} {
		p := f.progress(model.PlanGoal{Kind: "spend", Amount: 10000, Deadline: "2026-07", Accounts: []model.GoalAccount{{AccountID: id}}})
		require.Equal(t, []any{held, (10000 - held) / 2, false}, []any{p.Saved, p.Monthly, p.Done})
	}
	require.Equal(t, 10000., in.Accounts[0].Balance, "the forecast's accounts are left alone")
}

func TestSpendGoalWithOneAmount(t *testing.T) {
	trip := model.PlanCategory{ID: uuid.New(), Name: "Trip", Available: 5000}
	f := facts(trip)
	g := model.PlanGoal{Kind: "spend", Amount: 50000, Deadline: "2026-08", Funds: []model.GoalFund{{CategoryID: trip.ID, Spent: 15000}}}
	p := f.progress(g)
	require.Equal(t, []float64{50000, 15000, 5000, 30000, 10000}, []float64{p.Target, p.Spent, p.Saved, p.Remaining, p.Monthly})
	require.Equal(t, model.CategoryGoal{Type: "NEED", Target: 35000, Cadence: "none", CadenceFrequency: 1, TargetMonth: "2026-08", CreationMonth: "2026-06"}, p.Changes[0].To)
}

func TestEveryGoalGetsAnAmount(t *testing.T) {
	trip := model.PlanCategory{ID: uuid.New(), Name: "Trip"}
	f := facts(trip)
	goal := func(p model.GoalProgress) model.GoalProgress { p.Kind, p.Remaining = "spend", 90000; return p }
	linked := model.PlanGoal{Funds: []model.GoalFund{{CategoryID: trip.ID}}}
	list := model.Goals{Asks: 5000, Leaves: 20550, Goals: []model.GoalProgress{
		goal(model.GoalProgress{PlanGoal: model.PlanGoal{Deadline: "2027-05"}, Monthly: 5000}),
		goal(model.GoalProgress{Planned: 3000, OnTrack: true}),
		goal(model.GoalProgress{}),
		goal(model.GoalProgress{PlanGoal: linked}),
	}}
	f.suggestMonthly(&list)
	require.Equal(t, 5000., list.Goals[0].Suggested, "a date decides")
	require.Zero(t, list.Goals[1].Suggested, "money goes in already")
	require.Equal(t, 6200., list.Goals[2].Suggested, "half of the 12,550 left, in round hundreds")
	require.Zero(t, list.Goals[3].Suggested)
	require.Equal(t, 6200., list.Goals[3].Changes[0].To.Target)
	require.Equal(t, model.GoalTypeMonthlyFunding, list.Goals[3].Changes[0].To.Type)

	list.Leaves, list.Goals[2].Suggested = 1000, 0
	f.suggestMonthly(&list)
	require.Zero(t, list.Goals[2].Suggested, "income leaves nothing to suggest")
}

// What a goal needs a month stays put when this month's money comes in, however it comes.
func TestMoneyThatCameStraightIn(t *testing.T) {
	id, account := uuid.New(), uuid.New()
	need := func(c model.PlanCategory, balance, moved float64) float64 {
		c.ID = id
		f := facts(c)
		f.accounts[account] = model.Account{ID: account, Type: "asset", Balance: balance}
		return f.progress(model.PlanGoal{Kind: "spend", Amount: 100000, Deadline: "2026-09", Funds: []model.GoalFund{{CategoryID: id}},
			Accounts: []model.GoalAccount{{AccountID: account, Moved: moved}}}).Monthly
	}
	before := need(model.PlanCategory{}, 20000, 0)
	require.Equal(t, 20000., before)
	require.Equal(t, before, need(model.PlanCategory{Available: 10000, Received: 10000}, 20000, 0), "received")
	require.Equal(t, before, need(model.PlanCategory{Received: 10000}, 30000, 10000), "received, then moved to the account")
	require.Equal(t, before, need(model.PlanCategory{Available: 10000}, 10000, -10000), "taken back out of the account")
	require.Equal(t, before, need(model.PlanCategory{}, 40000, 20000), "exactly this month's share")
	require.Equal(t, 10000., need(model.PlanCategory{}, 70000, 50000), "a large amount at once: 30,000 over the three months after this one")
}

// The owner's own goal, 29 December 2026: two deposits, one just opened, and a target.
func TestLargeAmountThisMonth(t *testing.T) {
	id, fd, empty := uuid.New(), uuid.New(), uuid.New()
	c := model.PlanCategory{ID: id, Name: "Emergency savings", Available: 25715, Budgeted: 15715, Received: 10000,
		Goal: &model.CategoryGoal{Type: "MF", Target: 25715, CreationMonth: "2026-12"}}
	f := facts(c)
	f.month = "2026-12"
	f.accounts[fd] = model.Account{ID: fd, Type: "asset", Balance: 200000}
	f.accounts[empty] = model.Account{ID: empty, Type: "asset"}
	g := model.PlanGoal{Kind: "emergency", Amount: 410000, Scope: "usual", Deadline: "2027-07", Funds: []model.GoalFund{{CategoryID: id}},
		Accounts: []model.GoalAccount{{AccountID: fd, Moved: 200000}, {AccountID: empty}}}
	p := f.progress(g)
	require.Equal(t, []float64{225715, 184285, 26327}, []float64{p.Saved, p.Remaining, p.Monthly}, "184,285 over January to July")
	require.Equal(t, "2027-08", p.Projected, "eight months of 25,715")
	require.False(t, p.OnTrack)
	require.Equal(t, 26327., p.Changes[0].To.Target, "Behind comes with a way out")
	require.Equal(t, "2027-01", p.Changes[0].To.CreationMonth, "December has more than its share")

	c.Goal = &p.Changes[0].To
	f.categories[id] = c
	p = f.progress(g)
	require.True(t, p.OnTrack)
	require.Equal(t, 26327., p.Planned)
	require.Equal(t, "2027-07", p.Projected)
	require.Empty(t, p.Changes)

	// January, with the month's money in: nothing moves.
	f.month = "2027-01"
	c.Available, c.Budgeted, c.Received = 25715+26327, 26327, 0
	f.categories[id] = c
	g.Accounts[0].Moved = 0
	p = f.progress(g)
	require.Equal(t, 26327., p.Monthly)
	require.True(t, p.OnTrack)
	require.Equal(t, "2027-07", p.Projected)
}

func TestInvestingIsNotAnExpense(t *testing.T) {
	sip := model.PlanCategory{ID: uuid.New(), Usual: 50000, Invested: 48000}
	require.Equal(t, 2000., facts(sip).baseline(model.PlanGoal{Scope: "usual"}))
}
