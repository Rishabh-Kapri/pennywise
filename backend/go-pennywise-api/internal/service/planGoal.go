package service

import (
	"context"
	"errors"
	"slices"
	"strings"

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
	f := goalFacts{month: in.Today[:7], categories: map[uuid.UUID]model.PlanCategory{}, loans: map[uuid.UUID]loanState{}}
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
