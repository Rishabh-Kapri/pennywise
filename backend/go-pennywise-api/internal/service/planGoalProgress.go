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
	accounts   map[uuid.UUID]model.Account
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
		// Money moved from the goal's category to its account isn't an expense.
		saving := slices.ContainsFunc(g.Funds, func(x model.GoalFund) bool { return x.CategoryID == id })
		if g.Scope == "usual" && !saving || slices.Contains(g.Expenses, id) {
			total += expenses(c)
		}
	}
	return paise(total)
}

// expenses is what a month normally spends here, without what was only moved to
// the user's own investments.
func expenses(c model.PlanCategory) float64 { return paise(math.Max(c.Usual-c.Invested, 0)) }

// monthly is a target of an amount each month. When this month already has that
// much, it starts with the next one, which is how the amount was worked out.
func (f goalFacts) monthly(p model.GoalProgress, amount float64) model.CategoryGoal {
	from := f.month
	if p.Added >= amount {
		from = addMonthsToKey(from, 1)
	}
	return model.CategoryGoal{Type: model.GoalTypeMonthlyFunding, Target: amount, CreationMonth: from}
}

// planned is what a category is set to add this month: its target's ask, or
// what it has been getting when it has none with a date.
func (f goalFacts) planned(c model.PlanCategory) float64 {
	if c.Goal != nil && c.Goal.Type != model.GoalTypeTargetBalance {
		month := max(f.month, c.Goal.CreationMonth) // one that starts later is planned too
		need, _ := goalNeed(*c.Goal, month, c.Available-c.Budgeted-c.Received)
		return need
	}
	return c.Pace
}

// worth is an account's balance, or the value given to an asset.
func worth(a model.Account) float64 {
	if a.Value != nil {
		return *a.Value
	}
	return a.Balance
}

// divided says whether a spend goal's amount is split over its categories.
func divided(g model.PlanGoal) bool {
	total := 0.
	for _, x := range g.Funds {
		if x.Target <= 0 {
			return false
		}
		total += x.Target
	}
	return len(g.Funds) > 0 && len(g.Accounts) == 0 && (g.Amount == 0 || paise(total) == paise(g.Amount))
}

func (f goalFacts) progress(g model.PlanGoal) model.GoalProgress {
	g.Funds, g.Accounts = slices.Clone(g.Funds), slices.Clone(g.Accounts)
	if g.Accounts == nil {
		g.Accounts = []model.GoalAccount{}
	}
	p := model.GoalProgress{PlanGoal: g, Changes: []model.TargetChange{}, CategoriesCount: true}
	moved, pace := 0., 0.
	for i := range g.Accounts {
		a := &g.Accounts[i]
		account := f.accounts[a.AccountID]
		a.Name, a.Balance = account.Name, paise(worth(account))
		p.Saved += math.Max(a.Balance, 0)
		moved, pace = moved+a.Moved, pace+a.Pace
		if isCash(account.Type) {
			p.CategoriesCount = false
		}
	}
	// budgeted is what this month already added to Saved.
	budgeted, planned := 0., 0.
	for i, fund := range g.Funds {
		c := f.categories[fund.CategoryID]
		g.Funds[i].Name, g.Funds[i].Available = c.Name, paise(c.Available)
		if p.CategoriesCount {
			p.Saved += math.Max(c.Available, 0)
		}
		p.Spent += math.Max(fund.Spent, 0)
		p.Target += fund.Target
		budgeted += c.Budgeted + c.Received
		planned += f.planned(c)
	}
	if !p.CategoriesCount {
		budgeted = 0
	}
	if len(g.Accounts) > 0 {
		// Assigning money and moving it to the account are two steps of one
		// thing. Money taken out again is no longer added.
		budgeted, planned = math.Max(math.Max(budgeted, moved)+math.Min(moved, 0), 0), math.Max(planned, pace)
	}
	p.Added = paise(budgeted)
	if g.Amount > 0 {
		p.Target = g.Amount
	}
	if f.shift != nil {
		planned *= f.shift.scale
		p.Saved -= f.shift.taken[g.ID]
	}
	monthsLeft := float64(max(monthsApart(f.month, g.Deadline)+1, 1))
	// already is what this month has added. It keeps the amount steady as the
	// month's money comes in, and once there is more than that, only the months
	// after this one still have to add.
	perMonth := func(missing, already float64) float64 {
		if g.Deadline == "" {
			return 0
		}
		each := math.Ceil(math.Max(missing+already, 0) / monthsLeft)
		if already > each && monthsLeft > 1 {
			each = math.Ceil(math.Max(missing, 0) / (monthsLeft - 1))
		}
		return each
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
		if g.Amount == 0 {
			p.Target = paise(p.Baseline * float64(g.Months))
		}
		if p.Baseline > 0 {
			p.Covered = math.Round(p.Saved/p.Baseline*10) / 10
		}
		p.Remaining = math.Max(p.Target-p.Saved, 0)
		p.Monthly = perMonth(p.Target-p.Saved, budgeted)
		f.suggest(&p)
	case "spend":
		p.Remaining = math.Max(p.Target-p.Saved-p.Spent, 0)
		if !divided(g) {
			p.Monthly = perMonth(p.Target-p.Spent-p.Saved, budgeted)
			f.suggest(&p)
			break
		}
		for _, fund := range g.Funds {
			c := f.categories[fund.CategoryID]
			left := paise(fund.Target - math.Max(fund.Spent, 0))
			p.Monthly += perMonth(left-c.Available, c.Budgeted)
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
		if p.Done {
			p.Projected = f.month
		} else if p.Planned > 0 {
			// Like Monthly: this month counts as one, unless it has more than its share.
			n := int(math.Ceil((p.Remaining+budgeted)/p.Planned)) - 1
			if budgeted > p.Planned {
				n = int(math.Ceil(p.Remaining / p.Planned))
			}
			if n < 600 {
				p.Projected = addMonthsToKey(f.month, max(n, 0))
			}
		}
	}
	p.Saved, p.Spent, p.Target, p.Remaining, p.Planned = paise(p.Saved), paise(p.Spent), paise(p.Target), paise(p.Remaining), paise(p.Planned)
	return p
}

// suggest asks the first category for what the goal still lacks.
func (f goalFacts) suggest(p *model.GoalProgress) {
	if len(p.Funds) == 0 {
		return
	}
	first := f.categories[p.Funds[0].CategoryID]
	to := model.CategoryGoal{Type: model.GoalTypeTargetBalance, Target: math.Ceil(p.Target - p.Spent - p.Saved + math.Max(first.Available, 0))}
	switch {
	case len(p.Accounts) > 0:
		// The money moves on to an account, so a balance to keep would never be
		// reached. Ask for an amount each month instead, if there's a date.
		amount := p.Monthly
		for _, x := range p.Funds[1:] {
			amount -= f.planned(f.categories[x.CategoryID])
		}
		if amount > 0 {
			// To the rupee: a goal that says Behind has to say what to do.
			f.change(p, first.ID, f.monthly(*p, amount), 0)
		}
		return
	case p.Deadline != "" && p.Kind == "spend":
		to.Type, to.Cadence, to.TargetMonth = model.GoalTypeNeed, model.GoalCadenceNone, p.Deadline
	case p.Deadline != "":
		to.Type, to.TargetMonth = model.GoalTypeTargetBalanceByDate, p.Deadline
	}
	if to.Target > 0 {
		f.change(p, first.ID, to, 0.05)
	}
}

// change suggests a target unless the category already has it, or one near
// enough: usual spending moves a little every month and shouldn't nag.
func (f goalFacts) change(p *model.GoalProgress, id uuid.UUID, to model.CategoryGoal, near float64) {
	c, ok := f.categories[id]
	if !ok {
		return
	}
	if to.CreationMonth == "" {
		to.CreationMonth = f.month
	}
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
