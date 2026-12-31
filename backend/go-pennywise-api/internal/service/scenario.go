package service

import (
	"context"
	"errors"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/google/uuid"
)

var ErrInvalidScenario = errors.New("each assumption needs a name, an amount and a date from today on")

const (
	scenarioDays     = 365
	maxScenarioItems = 30
)

// Scenarios compare a possible decision with the live plan. A comparison only
// reads; saving one keeps its assumptions and nothing else.
type Scenarios struct {
	Repo  repository.ScenarioRepository
	Goals PlanGoals
}

func (s Scenarios) List(ctx context.Context) ([]model.Scenario, error) {
	return s.Repo.Scenarios(ctx, utils.MustBudgetID(ctx))
}

func checkItems(items []model.ScenarioItem) ([]model.ScenarioItem, error) {
	if len(items) == 0 || len(items) > maxScenarioItems {
		return nil, ErrInvalidScenario
	}
	items = slices.Clone(items)
	for n := range items {
		i := &items[n]
		i.Name = strings.TrimSpace(i.Name)
		_, err := time.Parse(time.DateOnly, i.Date)
		if err != nil || i.Name == "" || len(i.Name) > 100 || !validMoney(math.Abs(i.Amount)) ||
			i.Until != "" && (!monthPattern.MatchString(i.Until) || i.Until < i.Date[:7]) {
			return nil, ErrInvalidScenario
		}
		if !i.Monthly {
			i.Until = ""
		}
	}
	return items, nil
}

func (s Scenarios) Save(ctx context.Context, id uuid.UUID, in model.Scenario, create bool) error {
	items, err := checkItems(in.Items)
	in.Name = strings.TrimSpace(in.Name)
	if err != nil || in.Name == "" || len(in.Name) > 100 {
		return ErrInvalidScenario
	}
	in.ID, in.Items = id, items
	return s.Repo.SaveScenario(ctx, utils.MustBudgetID(ctx), in, create)
}

func (s Scenarios) Delete(ctx context.Context, id uuid.UUID) error {
	return s.Repo.DeleteScenario(ctx, utils.MustBudgetID(ctx), id)
}

func (s Scenarios) Compare(ctx context.Context, items []model.ScenarioItem) (model.Comparison, error) {
	items, err := checkItems(items)
	if err != nil {
		return model.Comparison{}, err
	}
	until := dayFrom(scenarioDays)
	in, err := s.Goals.Forecasts.load(ctx, until)
	if err != nil {
		return model.Comparison{}, err
	}
	facts, err := s.Goals.facts(ctx, in)
	if err != nil {
		return model.Comparison{}, err
	}
	goals, err := s.Goals.Repo.PlanGoals(ctx, utils.MustBudgetID(ctx), in.Today)
	if err != nil {
		return model.Comparison{}, err
	}
	return compareScenario(in, facts, goals, items, until), nil
}

// goalShift is how a scenario changes what goals get.
type goalShift struct {
	scale float64               // what's left of each monthly contribution
	taken map[uuid.UUID]float64 // savings used up, by goal
	extra float64               // new monthly costs an emergency fund has to cover
}

func compareScenario(in forecastInput, facts goalFacts, goals []model.PlanGoal, items []model.ScenarioItem, until string) model.Comparison {
	list := assembleGoals(in, facts, goals)
	planned, funds := 0., map[uuid.UUID]bool{}
	for _, g := range list.Goals {
		if !g.Done {
			planned += g.Planned
		}
		for _, f := range g.Funds {
			funds[f.CategoryID] = true
		}
	}
	// A typical month: the first one may still be making good overspending.
	left := -planned
	for _, m := range previewMonths(in, 4).Months[1:] {
		left += incomeLeft(m, funds) / 3
	}
	left = paise(left)
	out := model.Comparison{From: in.Today, Live: scenarioSide(in, list, until)}
	out.Live.MonthlyLeft = left

	monthly, once := 0., 0.
	with := in
	with.Extra = nil
	for _, i := range items {
		// Start in the current month even when a saved series began years
		// ago. Count its monthly cost once, only if an occurrence is in view.
		before := len(with.Extra)
		first := max(0, monthsApart(i.Date[:7], in.Today[:7]))
		last := monthsApart(i.Date[:7], until[:7])
		for n := first; n <= last; n++ {
			on := monthsAfter(i.Date, n)
			if on > until || n > 0 && !i.Monthly || i.Until != "" && on[:7] > i.Until {
				break
			}
			if on < in.Today {
				continue
			}
			x := model.PlanItem{Date: on, Name: i.Name, Amount: i.Amount, Kind: "whatif"}
			if i.AccountID != nil {
				x.AccountID = *i.AccountID
			}
			with.Extra = append(with.Extra, x)
		}
		if len(with.Extra) == before {
			continue
		}
		if i.Monthly {
			monthly -= i.Amount
		} else {
			once -= i.Amount
		}
	}
	// A new monthly cost uses what income leaves first, then what goals get. A
	// one-off uses Ready to Assign first, then savings, the emergency fund's before others.
	shift := goalShift{scale: 1, taken: map[uuid.UUID]float64{}, extra: math.Max(monthly, 0)}
	if short := monthly - math.Max(left, 0); short > 0 && planned > 0 {
		shift.scale = math.Max(1-short/planned, 0)
	}
	short := once - math.Max(in.Base.ReadyToAssign, 0)
	for _, first := range []bool{true, false} {
		for _, g := range list.Goals {
			if (g.Kind == "emergency") == first && short > 0 && g.Kind != "loan" {
				shift.taken[g.ID] = math.Min(short, g.Saved)
				short -= shift.taken[g.ID]
			}
		}
	}
	facts.shift = &shift
	changed := model.Goals{}
	for _, g := range goals {
		changed.Goals = append(changed.Goals, facts.progress(g))
	}
	out.With = scenarioSide(with, changed, until)
	out.With.MonthlyLeft = paise(left - monthly)
	return out
}

func scenarioSide(in forecastInput, list model.Goals, until string) model.ScenarioSide {
	f := project(in, until, true)
	side := model.ScenarioSide{Balances: make([]float64, daysBetween(in.Today, until)+1), Lowest: math.Inf(1), Short: []model.ScenarioShort{}, Goals: []model.ScenarioGoal{}}
	for _, a := range f.Accounts {
		for d, b := range a.Balances {
			side.Balances[d] = paise(side.Balances[d] + b)
		}
		if a.Short != nil {
			side.Short = append(side.Short, model.ScenarioShort{Account: a.Name, Date: a.Short.Date, Amount: a.Short.Amount})
		}
	}
	for d, b := range side.Balances {
		if b < side.Lowest {
			side.Lowest, side.LowestOn = b, addDays(in.Today, d)
		}
	}
	for _, g := range list.Goals {
		side.Goals = append(side.Goals, model.ScenarioGoal{ID: g.ID, Name: g.Name, Projected: g.Projected, OnTrack: g.OnTrack})
	}
	if g := emergencyGoal(list); g != nil && g.Baseline > 0 {
		side.Covered = &g.Covered
	}
	return side
}
