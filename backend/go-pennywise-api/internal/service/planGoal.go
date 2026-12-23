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

var (
	ErrInvalidPlanGoal = errors.New("check the goal's name, categories, amounts and deadline")
	// ErrGoalMoved means the suggested targets changed since they were shown.
	ErrGoalMoved = errors.New("the suggestion has changed, look at it again")
)

// PlanGoals turn an outcome into category targets and follow it in its own
// terms. The money stays in categories; a target only changes on approval.
type PlanGoals struct {
	Repo      repository.PlanGoalRepository
	Forecasts Forecasts
	Reports   repository.ReportRepository
	Loans     repository.LoanMetadataRepository
	Targets   repository.CategoryGoalRepository
	Audit     repository.AuditedTxn
}

// loanState is a loan from its next EMI on.
type loanState struct {
	model.LoanOutlook
	next       string // the month of the next EMI
	terms      []model.LoanTerm
	categoryID *uuid.UUID
}

type goalFacts struct {
	month      string
	categories map[uuid.UUID]model.PlanCategory
	loans      map[uuid.UUID]loanState
	shift      *goalShift // nil for the live plan
}

func (l loanState) term(month string) model.LoanTerm {
	var current model.LoanTerm
	for i, t := range l.terms {
		if i == 0 || t.EffectiveOn <= monthEnd(month) {
			current = t
		}
	}
	return current
}

// payoff is the month the loan ends when extra is added to every EMI, or ""
// when the payments don't cover the interest.
func (l loanState) payoff(extra float64) string {
	balance, month := l.Balance, l.next
	for range 720 {
		if balance < 1 {
			return addMonthsToKey(month, -1)
		}
		t := l.term(month)
		interest := balance * t.Rate / 1200
		if t.Amount+extra <= interest {
			return ""
		}
		balance += interest - t.Amount - extra
		month = addMonthsToKey(month, 1)
	}
	return ""
}

// extraFor is the least added to every EMI that ends the loan by a month.
func (l loanState) extraFor(deadline string) float64 {
	by := func(extra float64) bool {
		end := l.payoff(extra)
		return end != "" && end <= deadline
	}
	if l.Balance < 1 || by(0) {
		return 0
	}
	low, high := 0., math.Ceil(l.Balance*1.1)
	if !by(high) {
		return high
	}
	for high-low > 1 {
		if mid := math.Floor((low + high) / 2); by(mid) {
			high = mid
		} else {
			low = mid
		}
	}
	return high
}

func newLoanState(loan model.LoanBalanceInput, name, month string, category *uuid.UUID) loanState {
	l := loanState{next: month, categoryID: category}
	l.ID, l.Name, l.Balance = loan.AccountID, name, loan.OriginalBalance
	l.terms = append([]model.LoanTerm{{EffectiveOn: loan.StartDate, Amount: loan.MonthlyPayment, Rate: loan.InterestRate}}, loan.Terms...)
	if months := loanSchedule(loan, month); len(months) > 0 {
		last := months[len(months)-1]
		l.Balance = paise(last.Balance)
		// Nothing is due in the month the money is lent.
		if last.Payment > last.Prepayment || last.Month == loan.StartDate[:7] && (loan.FirstPayment == nil || (*loan.FirstPayment)[:7] > last.Month) {
			l.next = addMonthsToKey(month, 1)
		}
	}
	l.EMI = l.term(l.next).Amount
	l.Payoff = l.payoff(0)
	return l
}

func (s PlanGoals) facts(ctx context.Context, in forecastInput) (goalFacts, error) {
	budget := utils.MustBudgetID(ctx)
	f := goalFacts{month: in.Today[:7], categories: map[uuid.UUID]model.PlanCategory{}, loans: map[uuid.UUID]loanState{}}
	for _, c := range in.Base.Categories {
		f.categories[c.ID] = c
	}
	// Changes agreed for later dates count too.
	loans, err := s.Reports.GetLoanBalanceInputs(ctx, budget, "2200-01-01", nil)
	if err != nil {
		return f, err
	}
	details, err := s.Loans.GetAllByBudgetId(ctx, budget)
	if err != nil {
		return f, err
	}
	category, name := map[uuid.UUID]*uuid.UUID{}, map[uuid.UUID]string{}
	for _, d := range details {
		category[d.AccountID] = d.CategoryID
	}
	for _, a := range in.Accounts {
		if !a.Closed {
			name[a.ID] = a.Name
		}
	}
	for _, loan := range loans {
		if name[loan.AccountID] != "" && loan.SettledOn == nil {
			f.loans[loan.AccountID] = newLoanState(loan, name[loan.AccountID], f.month, category[loan.AccountID])
		}
	}
	return f, nil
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

func (s PlanGoals) load(ctx context.Context) (forecastInput, goalFacts, []model.PlanGoal, error) {
	in, err := s.Forecasts.load(ctx, monthEnd(addMonthsToKey(dayFrom(0)[:7], 1)))
	if err != nil {
		return in, goalFacts{}, nil, err
	}
	facts, err := s.facts(ctx, in)
	if err != nil {
		return in, facts, nil, err
	}
	goals, err := s.Repo.PlanGoals(ctx, utils.MustBudgetID(ctx))
	return in, facts, goals, err
}

func (s PlanGoals) List(ctx context.Context) (model.Goals, error) {
	in, facts, goals, err := s.load(ctx)
	if err != nil {
		return model.Goals{}, err
	}
	return assembleGoals(in, facts, goals), nil
}

func assembleGoals(in forecastInput, facts goalFacts, goals []model.PlanGoal) model.Goals {
	out := model.Goals{Goals: []model.GoalProgress{}}
	funds := map[uuid.UUID]bool{}
	for _, g := range goals {
		p := facts.progress(g)
		out.Goals = append(out.Goals, p)
		if !p.Done {
			out.Asks += p.Monthly
		}
		for _, f := range g.Funds {
			funds[f.CategoryID] = true
		}
	}
	out.Asks, out.Leaves = paise(out.Asks), paise(incomeLeft(previewMonths(in, 1).Months[0], funds))
	return out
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

func (s PlanGoals) Options(ctx context.Context) (model.GoalOptions, error) {
	in, facts, _, err := s.load(ctx)
	out := model.GoalOptions{Categories: []model.GoalCategory{}, Loans: []model.LoanOutlook{}}
	if err != nil {
		return out, err
	}
	out.LoanPayments = facts.loanPayments()
	for _, c := range in.Base.Categories {
		out.Categories = append(out.Categories, model.GoalCategory{ID: c.ID, Name: c.Name, Group: c.Group, Available: c.Available, Usual: c.Usual})
	}
	for _, a := range in.Accounts {
		if l, ok := facts.loans[a.ID]; ok && l.Balance >= 1 {
			out.Loans = append(out.Loans, l.LoanOutlook)
		}
	}
	return out, nil
}

// check tidies a goal and drops what its kind doesn't use.
func checkGoal(g *model.PlanGoal, month string) error {
	g.Name = strings.TrimSpace(g.Name)
	if g.StartMonth == "" {
		g.StartMonth = month
	}
	if g.Name == "" || len(g.Name) > 100 || g.Deadline != "" && !monthPattern.MatchString(g.Deadline) || !monthPattern.MatchString(g.StartMonth) || len(g.Funds) > 50 {
		return ErrInvalidPlanGoal
	}
	g.Funds = slices.Clone(g.Funds)
	seen := map[uuid.UUID]bool{}
	for i, f := range g.Funds {
		if f.CategoryID == uuid.Nil || seen[f.CategoryID] || g.Kind == "spend" && !validMoney(f.Target) {
			return ErrInvalidPlanGoal
		}
		seen[f.CategoryID] = true
		if g.Kind != "spend" {
			g.Funds[i].Target = 0
		}
	}
	if g.Kind != "emergency" {
		g.Months, g.Scope, g.Expenses = 0, "", nil
	} else if g.Scope != "essentials" {
		g.Expenses = nil
	}
	if g.Kind != "loan" {
		g.LoanID = nil
	}
	g.Expenses = slices.Compact(slices.SortedFunc(slices.Values(g.Expenses), func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) }))
	ok := false
	switch g.Kind {
	case "emergency":
		ok = g.Months >= 1 && g.Months <= 60 && len(g.Funds) > 0 && (g.Scope == "usual" || g.Scope == "essentials" && len(g.Expenses) > 0)
	case "loan":
		ok = g.LoanID != nil && g.Deadline != "" && len(g.Funds) <= 1
	case "spend":
		ok = len(g.Funds) > 0
	}
	if !ok {
		return ErrInvalidPlanGoal
	}
	return nil
}

func (s PlanGoals) Save(ctx context.Context, id uuid.UUID, g model.PlanGoal, create bool) error {
	if err := checkGoal(&g, dayFrom(0)[:7]); err != nil {
		return err
	}
	if create && g.Deadline != "" && g.Deadline < dayFrom(0)[:7] {
		return ErrInvalidPlanGoal
	}
	g.ID = id
	kind := "UPDATE_GOAL"
	if create {
		kind = "ADD_GOAL"
	}
	op := operation(ctx, kind)
	return s.Audit.Do(ctx, op, func(ctx context.Context) error { return s.Repo.SavePlanGoal(ctx, op, g, create) })
}

func (s PlanGoals) Delete(ctx context.Context, id uuid.UUID) error {
	op := operation(ctx, "DELETE_GOAL")
	return s.Audit.Do(ctx, op, func(ctx context.Context) error { return s.Repo.DeletePlanGoal(ctx, op, id) })
}

// Apply sets the targets someone approved, and only if they're still the ones
// that would be suggested.
func (s PlanGoals) Apply(ctx context.Context, id uuid.UUID, approved map[uuid.UUID]float64) error {
	_, facts, goals, err := s.load(ctx)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(goals, func(g model.PlanGoal) bool { return g.ID == id })
	if at < 0 {
		return repository.ErrNotFound
	}
	todo := []model.TargetChange{}
	for _, c := range facts.progress(goals[at]).Changes {
		if amount, ok := approved[c.CategoryID]; ok {
			if amount != c.To.Target {
				return ErrGoalMoved
			}
			todo = append(todo, c)
		}
	}
	if len(todo) == 0 || len(todo) != len(approved) {
		return ErrGoalMoved
	}
	budget := utils.MustBudgetID(ctx)
	op := operation(ctx, "APPLY_GOAL")
	return s.Audit.Do(ctx, op, func(ctx context.Context) error {
		what := []string{}
		for _, c := range todo {
			what = append(what, c.Name+" "+rupees(c.To.Target))
			if err := s.Targets.Upsert(ctx, budget, c.CategoryID, c.To); err != nil {
				return err
			}
		}
		return s.Repo.LogTargets(ctx, op, goals[at], strings.Join(what, ", "))
	})
}
