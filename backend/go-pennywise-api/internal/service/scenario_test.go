package service

import (
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestScenarioLeavesTheLivePlanAlone(t *testing.T) {
	bank := account("Bank", "checking", 50000)
	food := model.PlanCategory{ID: uuid.New(), Name: "Food", Usual: 30000}
	fund := model.PlanCategory{ID: uuid.New(), Name: "Safety", Available: 60000, Goal: &model.CategoryGoal{Type: "MF", Target: 10000, CreationMonth: "2026-01"}}
	in := forecastInput{Today: "2026-06-10", Accounts: []model.Account{bank},
		Rules: []model.RecurringTransaction{{ID: uuid.New(), Name: "Pay", AccountID: bank.ID, Amount: 45000, Frequency: "MONTHLY", IntervalCount: 1, NextDate: "2026-07-01", Mode: "create"}},
		Base:  model.ForecastBase{Main: &bank.ID, ReadyToAssign: 5000, Categories: []model.PlanCategory{food, fund}, Everyday: map[uuid.UUID]float64{bank.ID: 1000}},
	}
	goals := []model.PlanGoal{{ID: uuid.New(), Name: "Safety", Kind: "emergency", Months: 4, Scope: "usual", Funds: []model.GoalFund{{CategoryID: fund.ID}}}}
	until := addDays(in.Today, scenarioDays)
	before := project(in, until, true)

	c := compareScenario(in, facts(food, fund), goals, []model.ScenarioItem{
		{Name: "Bike", Amount: -35000, Date: "2026-06-20"},
		{Name: "Bike EMI", Amount: -10000, Date: "2026-07-05", Monthly: true, Until: "2026-12"},
	}, until)
	require.Equal(t, before, project(in, until, true), "comparing changes nothing")
	require.Empty(t, in.Extra)

	require.Equal(t, 5000., c.Live.MonthlyLeft, "45,000 in, 30,000 of food, 10,000 for the fund")
	require.Equal(t, -5000., c.With.MonthlyLeft)
	require.Equal(t, 2., *c.Live.Covered)
	// 30,000 of the bike comes out of the fund, and a month costs 40,000 now.
	require.Equal(t, 0.8, *c.With.Covered)
	require.Equal(t, "2026-11", c.Live.Goals[0].Projected)
	require.Greater(t, c.With.Goals[0].Projected, "2027-01", "half the contribution and more to save")
	last := len(c.Live.Balances) - 1
	require.InDelta(t, 35000+6*10000, c.Live.Balances[last]-c.With.Balances[last], 0.01)
	require.Equal(t, c.Live.Balances[5], c.With.Balances[5], "nothing before it happens")
	require.Empty(t, c.Live.Short)
	require.NotEmpty(t, c.With.Short)

	// More income never invents progress on goals.
	c = compareScenario(in, facts(food, fund), goals, []model.ScenarioItem{{Name: "Raise", Amount: 20000, Date: "2026-07-01", Monthly: true}}, until)
	require.Equal(t, 25000., c.With.MonthlyLeft)
	require.Equal(t, c.Live.Goals, c.With.Goals)

	c = compareScenario(in, facts(food, fund), goals, []model.ScenarioItem{
		{Name: "Bike", Amount: -35000, Date: "2026-06-09"},
		{Name: "Expired", Amount: -5000, Date: "2020-05-31", Monthly: true, Until: "2026-05"},
		{Name: "Last payment yesterday", Amount: -6000, Date: "2026-02-09", Monthly: true, Until: "2026-06"},
		{Name: "Outside projection", Amount: -7000, Date: addDays(until, 1), Monthly: true},
	}, until)
	require.Equal(t, c.Live, c.With, "inactive items affect neither balances nor goals")

	c = compareScenario(in, facts(food, fund), goals, []model.ScenarioItem{
		{Name: "Today", Amount: -500, Date: in.Today},
		{Name: "Ongoing", Amount: -3000, Date: "2021-01-31", Monthly: true, Until: "2026-07"},
	}, until)
	require.Equal(t, 2000., c.With.MonthlyLeft)
	require.Equal(t, 500., c.Live.Balances[0]-c.With.Balances[0])
	require.Equal(t, 3500., c.Live.Balances[20]-c.With.Balances[20], "31st clamped to June 30")
	require.InDelta(t, 6500., c.Live.Balances[last]-c.With.Balances[last], 0.01)
}

func TestCheckItems(t *testing.T) {
	good := model.ScenarioItem{Name: "Car", Amount: -5, Date: "2026-06-10", Until: "2020-01"}
	good.Until = "2027-01"
	items, err := checkItems([]model.ScenarioItem{good})
	require.NoError(t, err)
	require.Empty(t, items[0].Until, "a one-off has no end")
	for _, bad := range []model.ScenarioItem{{Amount: -5, Date: "2026-06-10"}, {Name: "x", Date: "2026-06-10"}, {Name: "x", Amount: 5, Date: "10/6"}, {Name: "x", Amount: 5, Date: "2026-06-10", Monthly: true, Until: "2026-05"}} {
		_, err := checkItems([]model.ScenarioItem{bad})
		require.ErrorIs(t, err, ErrInvalidScenario)
	}
}
