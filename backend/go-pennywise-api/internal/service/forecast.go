package service

import (
	"cmp"
	"context"
	"errors"
	"math"
	"slices"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/google/uuid"
)

var ErrInvalidForecast = errors.New("choose 30, 60 or 90 days, or up to 12 months")

// Forecasts look ahead from today's balances and what is already known to be
// due. They only read: nothing here changes a balance or an assignment.
type Forecasts struct {
	Repo     repository.ForecastRepository
	Bills    Bills
	Expected repository.ExpectedPaymentRepository
	EMIs     repository.EMIPlanRepository
	Accounts repository.AccountRepository
}

type forecastInput struct {
	Today     string
	Accounts  []model.Account
	Bills     []model.Bill
	Cards     []model.CardDue
	Rules     []model.RecurringTransaction
	Owed      []model.ExpectedPayment
	EMIs      []model.EMIPlan
	Untracked int // payees paid monthly that no rule tracks
	Base      model.ForecastBase
	// Extra is what a scenario adds.
	Extra []model.PlanItem
}

// balance is what an account holds at the end of a day, from today on, going by
// what is entered. Account.Balance also counts everything dated later.
func (in forecastInput) balance(a model.Account, day string) float64 {
	held := a.Balance
	for _, e := range in.Base.Later {
		if e.AccountID == a.ID && e.Date > day {
			held -= e.Amount
		}
	}
	return paise(held)
}

func isCash(t string) bool { return t == "checking" || t == "savings" }

// load reads everything a projection up to a day needs.
func (s Forecasts) load(ctx context.Context, until string) (forecastInput, error) {
	budget, today := utils.MustBudgetID(ctx), dayFrom(0)
	in := forecastInput{Today: today}
	if err := s.Bills.Refresh(ctx, &budget); err != nil {
		return in, err
	}
	var err, failed error
	in.Bills, err = s.Bills.Repo.Bills(ctx, budget, today, today, until)
	failed = errors.Join(failed, err)
	in.Cards, err = s.Bills.Repo.CardDues(ctx, budget, today)
	failed = errors.Join(failed, err)
	in.Rules, err = s.Bills.Rules.GetAll(ctx, budget)
	failed = errors.Join(failed, err)
	in.Owed, err = s.Expected.ExpectedPayments(ctx, budget, nil, today)
	failed = errors.Join(failed, err)
	in.EMIs, err = s.EMIs.EMIPlans(ctx, budget, nil, today)
	failed = errors.Join(failed, err)
	in.Accounts, err = s.Accounts.GetAll(ctx, budget)
	failed = errors.Join(failed, err)
	untracked, err := s.Bills.Repo.Suggestions(ctx, budget, today)
	in.Untracked = len(untracked)
	failed = errors.Join(failed, err)
	in.Base, err = s.Repo.ForecastBase(ctx, budget, today)
	return in, errors.Join(failed, err)
}

func (s Forecasts) Balances(ctx context.Context, days int, everyday bool) (model.Forecast, error) {
	if days != 30 && days != 60 && days != 90 {
		return model.Forecast{}, ErrInvalidForecast
	}
	until := dayFrom(days)
	in, err := s.load(ctx, until)
	if err != nil {
		return model.Forecast{}, err
	}
	return project(in, until, everyday), nil
}

func (s Forecasts) Months(ctx context.Context, count int) (model.MonthPreviews, error) {
	if count < 1 || count > 12 {
		return model.MonthPreviews{}, ErrInvalidForecast
	}
	in, err := s.load(ctx, monthEnd(addMonthsToKey(dayFrom(0)[:7], count)))
	if err != nil {
		return model.MonthPreviews{}, err
	}
	return previewMonths(in, count), nil
}

func (s Forecasts) SetMinimum(ctx context.Context, account uuid.UUID, amount float64) error {
	if amount != 0 && !validMoney(amount) {
		return ErrInvalidForecast
	}
	return s.Repo.SetMinimum(ctx, utils.MustBudgetID(ctx), account, amount)
}

func monthEnd(month string) string {
	first, _ := time.Parse(time.DateOnly, month+"-01")
	return first.AddDate(0, 1, -1).Format(time.DateOnly)
}

// monthsAfter is the same day n months on, or that month's last day.
func monthsAfter(day string, n int) string {
	if n == 0 {
		return day
	}
	next, err := model.RecurringFrequencyMonthly.Next(model.Date(day), n, 0)
	if err != nil {
		return ""
	}
	return string(next)
}

func addDays(day string, n int) string {
	t, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return day
	}
	return t.AddDate(0, 0, n).Format(time.DateOnly)
}

// project runs every payment account forward day by day.
func project(in forecastInput, until string, everyday bool) model.Forecast {
	items, notes := cashItems(in, until, everyday)
	out := model.Forecast{From: in.Today, Until: until, Items: items, Notes: notes, Everyday: everyday, Accounts: []model.AccountForecast{}}
	days := daysBetween(in.Today, until)
	moves := map[uuid.UUID][]float64{}
	for _, a := range in.Accounts {
		if a.Closed || a.Deleted || !isCash(a.Type) && a.Type != "creditCard" {
			continue
		}
		out.EverydayPerDay += in.Base.Everyday[a.ID]
		if isCash(a.Type) {
			moves[a.ID] = make([]float64, days+1)
		}
	}
	out.EverydayPerDay = paise(out.EverydayPerDay)
	move := func(id uuid.UUID, day string, amount float64) {
		if m := moves[id]; m != nil {
			m[daysBetween(in.Today, day)] += amount
		}
	}
	for _, i := range items {
		move(i.AccountID, i.Date, i.Amount)
		if i.ToAccountID != nil {
			move(*i.ToAccountID, i.Date, -i.Amount)
		}
	}
	slack := map[uuid.UUID]float64{}
	for _, a := range in.Accounts {
		m := moves[a.ID]
		if m == nil {
			continue
		}
		f := model.AccountForecast{ID: a.ID, Name: a.Name, Balance: in.balance(a, in.Today), Minimum: in.Base.Minimums[a.ID], Balances: make([]float64, days+1), Lowest: math.Inf(1)}
		balance := f.Balance
		for d := range m {
			balance += m[d]
			if everyday && d > 0 {
				balance -= in.Base.Everyday[a.ID]
			}
			f.Balances[d] = paise(balance)
			if f.Balances[d] < f.Lowest {
				f.Lowest, f.LowestOn = f.Balances[d], addDays(in.Today, d)
			}
		}
		slack[a.ID] = math.Max(paise(f.Lowest-f.Minimum), 0)
		out.Idle.Spare += slack[a.ID]
		f.Short = shortfall(f, items, in.Today)
		out.Accounts = append(out.Accounts, f)
	}
	for n := range out.Accounts {
		if short := out.Accounts[n].Short; short != nil {
			out.Idle.Due += short.Amount
			short.Transfer = transferFor(out.Accounts, *short, slack)
		}
	}
	out.Idle.Spare = paise(out.Idle.Spare)
	out.Idle.Reserved = reserved(in, until, everyday)
	for _, a := range in.Accounts {
		// A card with no statement has to be paid too, on a day nobody knows.
		if a.Type == "creditCard" && !a.Closed && !a.Deleted && in.Base.Closings[a.ID] == "" {
			out.Idle.Due += math.Max(-in.balance(a, until), 0)
		}
	}
	out.Idle.Due = paise(out.Idle.Due)
	out.Idle.Amount = math.Max(paise(out.Idle.Spare-out.Idle.Reserved-out.Idle.Due), 0)
	return out
}

func shortfall(f model.AccountForecast, items []model.PlanItem, today string) *model.Shortfall {
	first := slices.IndexFunc(f.Balances, func(b float64) bool { return b < f.Minimum })
	if first < 0 {
		return nil
	}
	s := &model.Shortfall{Date: addDays(today, first), Balance: f.Balances[first], Items: []model.PlanItem{}}
	for _, i := range items {
		lands := i.AccountID == f.ID && i.Amount > 0 || i.ToAccountID != nil && *i.ToAccountID == f.ID
		if lands && i.Date > s.Date && s.NextIncome == "" {
			s.NextIncome = i.Date
		}
	}
	end := len(f.Balances)
	if s.NextIncome != "" {
		end = daysBetween(today, s.NextIncome)
	}
	worst := slices.Min(f.Balances[first:end])
	s.Amount = paise(f.Minimum - worst)
	worstOn := addDays(today, first+slices.Index(f.Balances[first:end], worst))
	for _, i := range items {
		if i.AccountID == f.ID && i.Amount < 0 && i.Date <= worstOn {
			s.Items = append(s.Items, i)
		}
	}
	slices.SortStableFunc(s.Items, func(a, b model.PlanItem) int { return cmp.Compare(a.Amount, b.Amount) })
	return s
}

// transferFor finds the account with the most to spare that can cover all of
// it, and takes it off what that account can still offer the others.
func transferFor(accounts []model.AccountForecast, short model.Shortfall, slack map[uuid.UUID]float64) *model.TransferIdea {
	need := math.Ceil(short.Amount)
	var from *model.AccountForecast
	for n := range accounts {
		a := &accounts[n]
		if a.Short == nil && slack[a.ID] >= need && (from == nil || slack[a.ID] > slack[from.ID]) {
			from = a
		}
	}
	if from == nil {
		return nil
	}
	slack[from.ID] -= need
	return &model.TransferIdea{FromID: from.ID, From: from.Name, Amount: need, By: short.Date}
}

// reserved is money categories hold that the forecast doesn't already show
// leaving, so the same rupee is never held back twice.
func reserved(in forecastInput, until string, everyday bool) float64 {
	leaving := map[uuid.UUID]float64{}
	planned, _ := expectedItems(in, until)
	for _, i := range planned {
		// What is entered for this month is off its category already.
		if i.Kind == "posted" && i.Date[:7] == in.Today[:7] {
			continue
		}
		if i.CategoryID != nil && i.Amount < 0 {
			leaving[*i.CategoryID] -= i.Amount
		}
	}
	total := 0.
	for _, c := range in.Base.Categories {
		held := c.Available
		for _, amount := range c.Assigned {
			held += amount
		}
		total += math.Max(held-leaving[c.ID], 0)
	}
	if everyday {
		for _, a := range in.Accounts {
			total -= in.Base.Everyday[a.ID] * float64(daysBetween(in.Today, until))
		}
	}
	return math.Max(paise(total), 0)
}
