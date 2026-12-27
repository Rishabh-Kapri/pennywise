package service

import (
	"math"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

type goalFacts struct {
	month      string
	categories map[uuid.UUID]model.PlanCategory
	loans      map[uuid.UUID]loanState
	shift      *goalShift // nil for the live plan
}

// loanPayments are the EMIs that no category's usual spending already holds.
func (f goalFacts) loanPayments() float64 {
	total := 0.
	for _, l := range f.loans {
		if l.Balance < 1 || l.categoryID != nil && f.categories[*l.categoryID].Usual > 0 {
			continue
		}
		total += l.EMI
	}
	return paise(total)
}

// baseline is a month of the expenses an emergency fund has to cover. Loan
// payments are always in it: they don't stop.
func (f goalFacts) baseline(g model.PlanGoal) float64 {
	total := f.loanPayments()
	for id, c := range f.categories {
		if g.Scope == "usual" || slices.Contains(g.Expenses, id) {
			total += c.Usual
		}
	}
	return paise(total)
}

// planned is what a category is set to add this month: its target's ask, or
// what it has been getting when it has none with a date.
func (f goalFacts) planned(c model.PlanCategory) float64 {
	if c.Goal != nil && c.Goal.Type != model.GoalTypeTargetBalance {
		need, _ := goalNeed(*c.Goal, f.month, c.Available-c.Budgeted)
		return need
	}
	return c.Pace
}

func (f goalFacts) progress(g model.PlanGoal) model.GoalProgress {
	p := model.GoalProgress{PlanGoal: g, Changes: []model.TargetChange{}}
	budgeted, planned := 0., 0.
	for _, fund := range g.Funds {
		c := f.categories[fund.CategoryID]
		p.Saved += math.Max(c.Available, 0)
		p.Spent += math.Max(fund.Spent, 0)
		p.Target += fund.Target
		budgeted += c.Budgeted
		planned += f.planned(c)
	}
	if f.shift != nil {
		planned *= f.shift.scale
		p.Saved -= f.shift.taken[g.ID]
	}
	monthsLeft := float64(max(monthsApart(f.month, g.Deadline)+1, 1))
	perMonth := func(missing float64) float64 {
		if g.Deadline == "" {
			return 0
		}
		return math.Ceil(math.Max(missing, 0) / monthsLeft)
	}
	switch g.Kind {
	case "loan":
		loan, ok := f.loans[*g.LoanID]
		if !ok || loan.Balance < 1 {
			p.Done, p.OnTrack = true, true
			break
		}
		p.Saved, p.Spent, p.Target, p.Remaining = 0, 0, loan.Balance, loan.Balance
		p.Monthly = loan.extraFor(g.Deadline)
		// One category can hold both the EMI and the extra.
		shared := func(id uuid.UUID) bool { return loan.categoryID != nil && *loan.categoryID == id }
		p.Planned = planned
		if slices.ContainsFunc(g.Funds, func(x model.GoalFund) bool { return shared(x.CategoryID) }) {
			p.Planned = math.Max(planned-loan.EMI, 0)
		}
		p.Projected = loan.payoff(p.Planned)
		p.OnTrack = p.Projected != "" && p.Projected <= g.Deadline
		if p.Monthly > 0 && len(g.Funds) > 0 {
			target := p.Monthly
			if shared(g.Funds[0].CategoryID) {
				target += loan.EMI
			}
			f.change(&p, g.Funds[0].CategoryID, model.CategoryGoal{Type: model.GoalTypeDebt, Target: target}, 0.02)
		}
	case "emergency":
		p.Spent = 0
		p.Baseline = f.baseline(g)
		if f.shift != nil {
			p.Baseline = paise(p.Baseline + f.shift.extra)
		}
		p.Target = paise(p.Baseline * float64(g.Months))
		if p.Baseline > 0 {
			p.Covered = math.Round(p.Saved/p.Baseline*10) / 10
		}
		p.Remaining = math.Max(p.Target-p.Saved, 0)
		p.Monthly = perMonth(p.Target - p.Saved + budgeted)
		if len(g.Funds) > 0 {
			// The first category takes what the others don't hold yet.
			first := f.categories[g.Funds[0].CategoryID]
			to := model.CategoryGoal{Type: model.GoalTypeTargetBalance, Target: math.Ceil(p.Target - p.Saved + math.Max(first.Available, 0))}
			if g.Deadline != "" {
				to.Type, to.TargetMonth = model.GoalTypeTargetBalanceByDate, g.Deadline
			}
			if to.Target > 0 {
				f.change(&p, first.ID, to, 0.05)
			}
		}
	case "spend":
		p.Remaining = math.Max(p.Target-p.Saved-p.Spent, 0)
		for _, fund := range g.Funds {
			c := f.categories[fund.CategoryID]
			left := paise(fund.Target - math.Max(fund.Spent, 0))
			p.Monthly += perMonth(left - c.Available + c.Budgeted)
			if left <= 0 {
				continue
			}
			to := model.CategoryGoal{Type: model.GoalTypeTargetBalance, Target: left}
			if g.Deadline != "" {
				to = model.CategoryGoal{Type: model.GoalTypeNeed, Target: left, Cadence: model.GoalCadenceNone, TargetMonth: g.Deadline}
			}
			f.change(&p, c.ID, to, 0)
		}
	}
	if g.Kind != "loan" {
		p.Planned = planned
		p.Done = p.Target > 0 && p.Remaining < 1
		p.OnTrack = p.Done || p.Planned > 0 && p.Planned+1 >= p.Monthly
		if missing := p.Remaining + budgeted; p.Done {
			p.Projected = f.month
		} else if p.Planned > 0 {
			if n := int(math.Ceil(missing/p.Planned)) - 1; n < 600 {
				p.Projected = addMonthsToKey(f.month, max(n, 0))
			}
		}
	}
	p.Saved, p.Spent, p.Target, p.Remaining, p.Planned = paise(p.Saved), paise(p.Spent), paise(p.Target), paise(p.Remaining), paise(p.Planned)
	return p
}

// change suggests a target unless the category already has it, or one near
// enough: usual spending moves a little every month and shouldn't nag.
func (f goalFacts) change(p *model.GoalProgress, id uuid.UUID, to model.CategoryGoal, near float64) {
	c, ok := f.categories[id]
	if !ok {
		return
	}
	to.CreationMonth = f.month
	now, _ := time.Parse("2006-01", f.month)
	if to.Normalize(now) != nil {
		return // the deadline has passed, or there's nothing to ask for
	}
	if g := c.Goal; g != nil && g.Type == to.Type && g.TargetMonth == to.TargetMonth && math.Abs(g.Target-to.Target) <= math.Max(1, near*to.Target) {
		return
	}
	p.Changes = append(p.Changes, model.TargetChange{CategoryID: id, Name: c.Name, From: c.Goal, To: to})
}

// incomeLeft is what a month's expected income leaves for the goals' categories.
func incomeLeft(m model.MonthPreview, funds map[uuid.UUID]bool) float64 {
	left := m.Income
	for _, l := range m.Lines {
		if l.ID == nil || !funds[*l.ID] {
			left -= l.Needed
		}
	}
	return left
}
