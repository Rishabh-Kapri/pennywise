package service

import (
	"context"
	"math"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/google/uuid"
)

const (
	// healthMonths is how far the trends go back.
	healthMonths = 12
	// healthWindow is how many full months a share of income covers, so one
	// bonus or one big bill doesn't decide it.
	healthWindow = 3
)

// Health puts seven indicators side by side, each with what it's made of.
type Health struct {
	Goals   PlanGoals
	Reports *ReportService
}

// monthMoney is one month's flows and what was there at its end.
type monthMoney struct {
	model.HealthMonth
	Income, Spending, Debt float64
	NetWorth               float64
	Known                  bool // something was recorded by then
}

func (s Health) Get(ctx context.Context) (model.Health, error) {
	in, facts, goals, err := s.Goals.load(ctx)
	if err != nil {
		return model.Health{}, err
	}
	// Two extra windows: one for the first ratio, one for the first yearly growth.
	last := facts.month
	first := addMonthsToKey(last, -2*healthMonths)
	flows, err := s.Reports.GetCashFlow(ctx, model.ReportParams{StartMonth: first, EndMonth: last})
	if err != nil {
		return model.Health{}, err
	}
	worth, err := s.Reports.GetNetWorth(ctx, model.ReportParams{StartMonth: first, EndMonth: last})
	if err != nil {
		return model.Health{}, err
	}
	list := assembleGoals(in, facts, goals)
	fund, accounts := []uuid.UUID{}, []uuid.UUID{}
	if g := emergencyGoal(list); g != nil {
		for _, f := range g.Funds {
			if g.CategoriesCount {
				fund = append(fund, f.CategoryID)
			}
		}
		for _, a := range g.Accounts {
			accounts = append(accounts, a.AccountID)
		}
	}
	rest, err := s.Goals.Forecasts.Repo.HealthMonths(ctx, utils.MustBudgetID(ctx), fund, accounts, first, last)
	if err != nil {
		return model.Health{}, err
	}
	months, known := []monthMoney{}, false
	for i, r := range rest {
		m := monthMoney{HealthMonth: r, Income: flows.Income.Totals[r.Month], Spending: flows.Spending.Totals[r.Month]}
		for _, t := range flows.Transfers {
			if t.Kind == "debt" {
				m.Debt += t.Out[r.Month]
			}
		}
		if i < len(worth.Months) {
			w := worth.Months[i]
			m.NetWorth = w.NetWorth
			known = known || w.Assets != 0 || w.Liabilities != 0
		}
		m.Known = known
		months = append(months, m)
	}
	return assembleHealth(months, list), nil
}

func emergencyGoal(list model.Goals) *model.GoalProgress {
	for i := range list.Goals {
		if list.Goals[i].Kind == "emergency" {
			return &list.Goals[i]
		}
	}
	return nil
}

// assembleHealth reads months that end with the current, unfinished one.
func assembleHealth(months []monthMoney, list model.Goals) model.Health {
	now := len(months) - 1
	out := model.Health{Month: months[now].Month}
	trend := func(at func(i int) *float64) []model.HealthPoint {
		points := []model.HealthPoint{}
		for i := max(now-healthMonths, 0); i <= now; i++ {
			points = append(points, model.HealthPoint{Month: months[i].Month, Value: at(i)})
		}
		return points
	}
	// sums adds up the full months of the window ending at i.
	sums := func(i int) (m monthMoney, ok bool) {
		if i-healthWindow+1 < 0 || !months[i-healthWindow+1].Known {
			return m, false
		}
		for _, x := range months[i-healthWindow+1 : i+1] {
			m.Income, m.Spending, m.Debt, m.Fixed = m.Income+x.Income, m.Spending+x.Spending, m.Debt+x.Debt, m.Fixed+x.Fixed
		}
		return m, m.Income > 0
	}
	// share is a part of income over the last full months.
	share := func(key string, part func(monthMoney) float64, inputs func(monthMoney) []model.HealthInput) {
		h := model.HealthIndicator{Key: key, Unit: "percent", Inputs: []model.HealthInput{}}
		at := func(i int) *float64 {
			if i == now { // the month isn't over
				return nil
			}
			m, ok := sums(i)
			if !ok {
				return nil
			}
			v := math.Round(part(m)/m.Income*1000) / 10
			return &v
		}
		h.Trend = trend(at)
		h.Trend = h.Trend[:len(h.Trend)-1]
		if now > 0 {
			h.Value = at(now - 1)
		}
		if h.Value == nil {
			h.Note = "Needs three full months with income."
		} else {
			m, _ := sums(now - 1)
			h.Inputs = inputs(m)
			h.Note = "Over the last three full months."
		}
		out.Indicators = append(out.Indicators, h)
	}

	share("savings", func(m monthMoney) float64 { return m.Income - m.Spending - m.Debt }, func(m monthMoney) []model.HealthInput {
		return []model.HealthInput{{Label: "Income", Amount: paise(m.Income)}, {Label: "Spending", Amount: paise(-m.Spending)}, {Label: "Loan and debt payments", Amount: paise(-m.Debt)}}
	})

	emergency := model.HealthIndicator{Key: "emergency", Unit: "months", Inputs: []model.HealthInput{}, Trend: []model.HealthPoint{}}
	if g := emergencyGoal(list); g == nil {
		emergency.Note = "Add an emergency fund goal to choose which expenses it should cover."
	} else if g.Baseline > 0 {
		covered := func(saved float64) *float64 {
			v := math.Round(math.Max(saved, 0)/g.Baseline*10) / 10
			return &v
		}
		emergency.Value = covered(g.Saved)
		emergency.Note = "Uses the expenses chosen in " + g.Name + ". Earlier months are measured against today’s expenses."
		emergency.Inputs = []model.HealthInput{{Label: "Set aside", Amount: g.Saved}, {Label: "A month of expenses", Amount: g.Baseline}}
		emergency.Trend = trend(func(i int) *float64 {
			if !months[i].Known {
				return nil
			}
			if i == now {
				return emergency.Value // so far, not what is entered for later
			}
			return covered(months[i].Fund)
		})
	} else {
		emergency.Note = "There’s no spending yet in the expenses it covers."
	}
	out.Indicators = append(out.Indicators, emergency)

	share("debt", func(m monthMoney) float64 { return m.Debt }, func(m monthMoney) []model.HealthInput {
		return []model.HealthInput{{Label: "Loan and debt payments", Amount: paise(m.Debt)}, {Label: "Income", Amount: paise(m.Income)}}
	})
	share("fixed", func(m monthMoney) float64 { return m.Fixed + m.Debt }, func(m monthMoney) []model.HealthInput {
		return []model.HealthInput{{Label: "Recurring payments and card EMIs", Amount: paise(m.Fixed)}, {Label: "Loan and debt payments", Amount: paise(m.Debt)}, {Label: "Income", Amount: paise(m.Income)}}
	})

	cash := func(m monthMoney) *float64 {
		if !m.Known {
			return nil
		}
		v := paise(m.Cash + m.Cards)
		return &v
	}
	out.Indicators = append(out.Indicators, model.HealthIndicator{Key: "cash", Unit: "money", Value: cash(months[now]),
		Note:   "In checking and savings, less what cards owe. Some of it may be set aside in categories.",
		Inputs: []model.HealthInput{{Label: "Checking and savings", Amount: paise(months[now].Cash)}, {Label: "Owed on cards", Amount: paise(months[now].Cards)}},
		Trend:  trend(func(i int) *float64 { return cash(months[i]) })})

	growth := func(i int) *float64 {
		if i-healthMonths < 0 || !months[i-healthMonths].Known {
			return nil
		}
		v := paise(months[i].NetWorth - months[i-healthMonths].NetWorth)
		return &v
	}
	worth := model.HealthIndicator{Key: "networth", Unit: "money", Value: growth(now), Inputs: []model.HealthInput{}, Trend: trend(growth)}
	if worth.Value == nil {
		worth.Note = "Needs a year of history."
	} else {
		worth.Note = "Change over the last twelve months."
		worth.Inputs = []model.HealthInput{{Label: "Net worth now", Amount: paise(months[now].NetWorth)}, {Label: "A year ago", Amount: paise(months[now-healthMonths].NetWorth)}}
	}
	out.Indicators = append(out.Indicators, worth)

	goals := model.HealthIndicator{Key: "goals", Unit: "goals", Of: float64(len(list.Goals)), Inputs: []model.HealthInput{}, Trend: []model.HealthPoint{}}
	if len(list.Goals) == 0 {
		goals.Note = "No goals yet."
	} else {
		on := 0.
		for _, g := range list.Goals {
			label := g.Name + ": behind"
			if g.OnTrack {
				label = g.Name + ": on track"
				on++
			}
			goals.Inputs = append(goals.Inputs, model.HealthInput{Label: label, Amount: g.Remaining, Unit: "left"})
		}
		goals.Value = &on
		goals.Note = "As of today. Past months aren’t kept."
	}
	out.Indicators = append(out.Indicators, goals)
	return out
}
