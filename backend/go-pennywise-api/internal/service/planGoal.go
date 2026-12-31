package service

import (
	"context"
	"errors"
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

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

func (s PlanGoals) facts(ctx context.Context, in forecastInput) (goalFacts, error) {
	budget := utils.MustBudgetID(ctx)
	f := goalFacts{month: in.Today[:7], categories: map[uuid.UUID]model.PlanCategory{}, accounts: map[uuid.UUID]model.Account{}, loans: map[uuid.UUID]loanState{}}
	for _, c := range in.Base.Categories {
		f.categories[c.ID] = c
	}
	// Changes agreed for later dates count too.
	loans, err := s.Reports.GetLoanBalanceInputs(ctx, model.ReportParams{BudgetID: budget, End: "2200-01-01"})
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
	// A goal counts what is there today, not what is entered for later.
	held, err := s.Forecasts.Accounts.HeldOn(ctx, budget, in.Today)
	if err != nil {
		return f, err
	}
	for _, a := range in.Accounts {
		a.Balance, a.Value = held[a.ID], nil
		f.accounts[a.ID] = a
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

func (s PlanGoals) load(ctx context.Context) (forecastInput, goalFacts, []model.PlanGoal, error) {
	in, err := s.Forecasts.load(ctx, monthEnd(addMonthsToKey(dayFrom(0)[:7], 1)))
	if err != nil {
		return in, goalFacts{}, nil, err
	}
	facts, err := s.facts(ctx, in)
	if err != nil {
		return in, facts, nil, err
	}
	goals, err := s.Repo.PlanGoals(ctx, utils.MustBudgetID(ctx), in.Today)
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
	facts.suggestMonthly(&out)
	return out
}

// suggestMonthly gives every unfinished savings goal an amount to set aside.
// One with a date needs what it needs; those without share what expected income
// leaves once the others have theirs.
func (f goalFacts) suggestMonthly(list *model.Goals) {
	spare, waiting := list.Leaves-list.Asks, []*model.GoalProgress{}
	for i := range list.Goals {
		g := &list.Goals[i]
		switch {
		case g.Kind == "loan" || g.Done:
		case g.Deadline != "":
			if len(g.Funds) == 0 && !g.OnTrack {
				g.Suggested = g.Monthly
			}
		case g.Planned > 0:
			spare -= g.Planned
		default:
			waiting = append(waiting, g)
		}
	}
	for _, g := range waiting {
		share := math.Min(math.Floor(spare/float64(len(waiting))/100)*100, math.Ceil(g.Remaining))
		if share <= 0 {
			continue
		}
		if len(g.Funds) == 0 {
			g.Suggested = share
		} else if id := g.Funds[0].CategoryID; f.categories[id].Goal == nil {
			g.Changes = []model.TargetChange{}
			f.change(g, id, f.monthly(*g, share), 0)
		}
	}
}

func (s PlanGoals) Options(ctx context.Context) (model.GoalOptions, error) {
	in, facts, goals, err := s.load(ctx)
	out := model.GoalOptions{Accounts: []model.GoalAccountOption{}, Categories: []model.GoalCategory{}, Loans: []model.LoanOutlook{}}
	if err != nil {
		return out, err
	}
	out.LoanPayments = facts.loanPayments()
	used := map[uuid.UUID]*model.PlanGoal{}
	for i, g := range goals {
		for _, f := range g.Funds {
			used[f.CategoryID] = &goals[i]
		}
		for _, a := range g.Accounts {
			used[a.AccountID] = &goals[i]
		}
	}
	for _, c := range in.Base.Categories {
		option := model.GoalCategory{ID: c.ID, Name: c.Name, Group: c.Group, Available: c.Available, Usual: expenses(c)}
		if g := used[c.ID]; g != nil {
			option.GoalID, option.Goal = &g.ID, g.Name
		}
		out.Categories = append(out.Categories, option)
	}
	for _, a := range in.Accounts {
		if a.Closed || !isCash(a.Type) && a.Type != "asset" {
			continue
		}
		option := model.GoalAccountOption{ID: a.ID, Name: a.Name, Balance: paise(facts.accounts[a.ID].Balance), InBudget: isCash(a.Type)}
		if g := used[a.ID]; g != nil {
			option.GoalID, option.Goal = &g.ID, g.Name
		}
		out.Accounts = append(out.Accounts, option)
	}
	slices.SortStableFunc(out.Accounts, func(a, b model.GoalAccountOption) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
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
	if g.Description != nil {
		text := strings.TrimSpace(*g.Description)
		g.Description = &text
		if utf8.RuneCountInString(text) > 500 {
			return ErrInvalidPlanGoal
		}
	}
	if g.Name == "" || len(g.Name) > 100 || g.Amount != 0 && !validMoney(g.Amount) || len(g.Accounts) > 50 || g.Deadline != "" && !monthPattern.MatchString(g.Deadline) || !monthPattern.MatchString(g.StartMonth) || len(g.Funds) > 50 {
		return ErrInvalidPlanGoal
	}
	g.Funds = slices.Clone(g.Funds)
	seen, parts := map[uuid.UUID]bool{}, 0.
	for _, a := range g.Accounts {
		if a.AccountID == uuid.Nil || seen[a.AccountID] {
			return ErrInvalidPlanGoal
		}
		seen[a.AccountID] = true
	}
	for i, f := range g.Funds {
		if f.CategoryID == uuid.Nil || seen[f.CategoryID] || f.Target != 0 && !validMoney(f.Target) {
			return ErrInvalidPlanGoal
		}
		parts += f.Target
		seen[f.CategoryID] = true
		if g.Kind != "spend" {
			g.Funds[i].Target = 0
		}
	}
	switch {
	case g.Kind == "spend" && g.Amount == 0:
		g.Amount = paise(parts) // an app from before goals had an amount
	case g.Kind == "emergency" && g.Amount > 0:
		g.Months, g.Scope, g.Expenses = 0, "usual", nil // only to say how long it lasts
	case g.Kind == "loan":
		g.Amount = 0
		if g.Accounts != nil {
			g.Accounts = []model.GoalAccount{}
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
		ok = (g.Amount > 0 || g.Months >= 1 && g.Months <= 60) && (g.Scope == "usual" || g.Scope == "essentials" && len(g.Expenses) > 0)
	case "loan":
		ok = g.LoanID != nil && g.Deadline != "" && len(g.Funds) <= 1
	case "spend":
		ok = g.Amount > 0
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
	in, facts, goals, err := s.load(ctx)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(goals, func(g model.PlanGoal) bool { return g.ID == id })
	if at < 0 {
		return repository.ErrNotFound
	}
	todo := []model.TargetChange{}
	for _, c := range assembleGoals(in, facts, goals).Goals[at].Changes {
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

// Fund links a category to a goal that has none and gives it the suggested
// monthly target, both or neither.
func (s PlanGoals) Fund(ctx context.Context, id, category uuid.UUID, amount float64) error {
	in, facts, goals, err := s.load(ctx)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(goals, func(g model.PlanGoal) bool { return g.ID == id })
	c, ok := facts.categories[category]
	if at < 0 || !ok {
		return repository.ErrNotFound
	}
	progress := assembleGoals(in, facts, goals).Goals[at]
	if progress.Suggested <= 0 || amount != progress.Suggested {
		return ErrGoalMoved
	}
	target := facts.monthly(progress, amount)
	if err := target.Normalize(time.Now()); err != nil {
		return ErrInvalidPlanGoal
	}
	goal := goals[at]
	goal.Funds = []model.GoalFund{{CategoryID: category}}
	op := operation(ctx, "APPLY_GOAL")
	return s.Audit.Do(ctx, op, func(ctx context.Context) error {
		if err := s.Repo.SavePlanGoal(ctx, op, goal, false); err != nil {
			return err
		}
		if err := s.Targets.Upsert(ctx, op.BudgetID, category, target); err != nil {
			return err
		}
		return s.Repo.LogTargets(ctx, op, goal, c.Name+" "+rupees(amount))
	})
}
