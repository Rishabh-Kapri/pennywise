package service

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/google/uuid"
)

var ErrInvalidForecast = errors.New("choose 30, 60 or 90 days, or up to 12 months")

// lateDays is how long an unseen payment still counts as about to leave. After
// that it's more likely paid from somewhere Pennywise can't see.
const lateDays = 10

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

// expectedItems lists what is known or likely to move by a day, on the account
// it moves on. Charges on a card stay on the card here.
func expectedItems(in forecastInput, until string) ([]model.PlanItem, []string) {
	items, notes := []model.PlanItem{}, []string{}
	types := map[uuid.UUID]string{}
	for _, a := range in.Accounts {
		if !a.Closed && !a.Deleted {
			types[a.ID] = a.Type
		}
	}
	add := func(item model.PlanItem) {
		if item.Date > until || item.Date == "" {
			return
		}
		if t := types[item.AccountID]; !isCash(t) && t != "creditCard" {
			if in.Base.Main == nil {
				return
			}
			item.AccountID, item.Assumed = *in.Base.Main, true
		}
		if item.Date < in.Today {
			item.Date, item.Late = in.Today, true
		}
		item.Amount = paise(item.Amount)
		items = append(items, item)
	}
	rules, lastBill := map[uuid.UUID]model.RecurringTransaction{}, map[uuid.UUID]float64{}
	for _, r := range in.Rules {
		rules[r.ID] = r
	}
	// aim sends a transfer where its payee says. False: it pays a card, whose
	// statement already says what is due.
	aim := func(item *model.PlanItem, payee *uuid.UUID) bool {
		if payee == nil {
			return true
		}
		to, ok := in.Base.Transfers[*payee]
		if !ok {
			return true
		}
		if types[to] == "creditCard" {
			return false
		}
		if isCash(types[to]) {
			if item.Amount > 0 {
				item.AccountID, to, item.Amount = to, item.AccountID, -item.Amount
			}
			item.ToAccountID, item.Kind = &to, "rule"
		}
		return true
	}

	old := 0
	for _, b := range in.Bills {
		if b.RuleID != nil {
			lastBill[*b.RuleID] = b.Amount
		}
		if b.Status != "upcoming" && b.Status != "unconfirmed" || b.Problem != "" {
			continue
		}
		if daysBetween(b.DueDate, in.Today) > lateDays {
			old++
			continue
		}
		item := model.PlanItem{Date: b.DueDate, Name: b.Party, Amount: -b.Amount, Kind: "bill", Estimated: b.Estimated}
		if b.AccountID != nil {
			item.AccountID = *b.AccountID
		}
		id := b.ID
		if b.RuleID == nil {
			item.BillID = &id
		} else if r, ok := rules[*b.RuleID]; ok {
			item.CategoryID = r.CategoryID
			if !aim(&item, r.PayeeID) {
				continue
			}
		}
		add(item)
	}
	if old > 0 {
		notes = append(notes, fmt.Sprintf("Left out: %s more than %d days late with no payment seen. Check Upcoming bills.", count(old, "bill", "bills"), lateDays))
	}

	billed := addDays(in.Today, billHorizonDays)
	for _, r := range in.Rules {
		if r.Paused || r.Deleted {
			continue
		}
		on, amount := r.NextDate, r.Amount
		if last, ok := lastBill[r.ID]; ok && amount < 0 {
			amount = -last
		}
		for range 400 {
			if string(on) > until || r.EndDate != nil && *r.EndDate != "" && on > *r.EndDate {
				break
			}
			// Nearer dates of a tracked rule are bills already.
			if r.Mode != model.RecurringModeTrack || string(on) > billed {
				item := model.PlanItem{Date: string(on), AccountID: r.AccountID, CategoryID: r.CategoryID, Name: r.Name, Amount: amount, Kind: "rule", Estimated: r.Mode == model.RecurringModeTrack}
				if amount > 0 {
					item.Kind, item.CategoryID = "income", nil
				}
				if aim(&item, r.PayeeID) {
					add(item)
				}
			}
			next, err := r.Frequency.Next(on, r.IntervalCount, r.AnchorDay)
			if err != nil || next <= on {
				break
			}
			on = next
		}
	}

	for _, i := range in.Base.Income {
		for n := 1; n < 40 && monthsAfter(i.LastDate, n) <= until; n++ {
			on := monthsAfter(i.LastDate, n)
			late := on <= in.Today
			if late {
				if monthsAfter(i.LastDate, n+1) <= in.Today {
					continue
				}
				on = addDays(in.Today, 1)
			}
			add(model.PlanItem{Date: on, AccountID: i.AccountID, Name: i.Name, Amount: i.Amount, Kind: "income", Estimated: true, Late: late})
		}
	}

	for _, l := range in.Base.Loans {
		for n := 1; n < 40 && monthsAfter(l.LastDate, n) <= until; n++ {
			on, amount := monthsAfter(l.LastDate, n), 0.
			for _, t := range l.Terms {
				if t.From <= on {
					amount = t.Amount
				}
			}
			if amount <= 0 || daysBetween(on, in.Today) > lateDays {
				continue
			}
			item := model.PlanItem{Date: on, CategoryID: l.CategoryID, Name: l.Name + " EMI", Amount: -amount, Kind: "loan", Estimated: true}
			if l.PayerID != nil {
				item.AccountID = *l.PayerID
			}
			add(item)
		}
	}

	for _, e := range in.EMIs {
		if e.Status == "upfront" {
			continue // the purchase itself is on the card
		}
		for n := len(e.Instalments); n < e.Months; n++ {
			if on := monthsAfter(e.FirstDate, n); on > in.Today {
				add(model.PlanItem{Date: on, AccountID: e.Purchase.AccountID, CategoryID: e.Purchase.CategoryID, Name: e.Purchase.Payee + " EMI", Amount: -e.Instalment, Kind: "emi"})
			}
		}
	}

	for _, o := range in.Owed {
		if o.Status != "waiting" || o.DueDate == nil || *o.DueDate < in.Today {
			continue // an overdue one may never come
		}
		add(model.PlanItem{Date: *o.DueDate, AccountID: in.Base.OwedAccounts[o.ID], Name: o.Party, Amount: o.Amount - o.Received, Kind: "owed", Estimated: true})
	}
	for _, x := range in.Extra {
		add(x) // compareScenario has already selected the in-range occurrences.
	}
	if in.Untracked > 0 {
		notes = append(notes, fmt.Sprintf("Left out: %s monthly. Track them under Upcoming bills to count them.", count(in.Untracked, "payment that looks", "payments that look")))
	}
	return items, notes
}

func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

func addDays(day string, n int) string {
	t, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return day
	}
	return t.AddDate(0, 0, n).Format(time.DateOnly)
}

// cardPayments turns what is owed and charged on cards into payments from the
// accounts that pay them: a charge is due with the statement it falls into.
func cardPayments(in forecastInput, charges []model.PlanItem, until string, everyday bool) ([]model.PlanItem, []string) {
	out, notes := []model.PlanItem{}, []string{}
	dues := map[uuid.UUID]model.CardDue{}
	for _, d := range in.Cards {
		dues[d.AccountID] = d
	}
	for _, a := range in.Accounts {
		if a.Type != "creditCard" || a.Closed || a.Deleted {
			continue
		}
		owed := paise(-a.Balance)
		due, ok := dues[a.ID]
		closed := in.Base.Closings[a.ID]
		if !ok || closed == "" {
			if owed > 0 {
				notes = append(notes, fmt.Sprintf("%s owes %s. Import a statement to see when it's due.", a.Name, rupees(owed)))
			}
			continue
		}
		payer, assumed := in.Base.CardPayers[a.ID], false
		if payer == uuid.Nil {
			if in.Base.Main == nil {
				continue
			}
			payer, assumed = *in.Base.Main, true
		}
		pay := func(on string, amount float64, estimated bool) {
			if amount = paise(amount); amount <= 0 || on > until {
				return
			}
			item := model.PlanItem{Date: on, AccountID: payer, Name: a.Name + " bill", Amount: -amount, Kind: "card", Estimated: estimated, Assumed: assumed}
			if on < in.Today {
				item.Date, item.Late = in.Today, true
			}
			out = append(out, item)
		}
		if due.Status != "paid" && daysBetween(due.DueDate, in.Today) <= lateDays {
			pay(due.DueDate, due.Remaining, false)
			owed -= due.Remaining
		}
		// Statement n closes and falls due n months after the newest one.
		cycle := func(day string) int {
			for n := 1; n < 60; n++ {
				if monthsAfter(due.DueDate, n) >= in.Today && (day == in.Today || monthsAfter(closed, n) >= day) {
					return n
				}
			}
			return 0
		}
		later := map[int]float64{cycle(in.Today): owed}
		for _, c := range charges {
			if c.AccountID == a.ID {
				later[cycle(max(c.Date, addDays(in.Today, 1)))] -= c.Amount
			}
		}
		if perDay := in.Base.Everyday[a.ID]; everyday && perDay > 0 {
			for day := addDays(in.Today, 1); day <= until; day = addDays(day, 1) {
				later[cycle(day)] += perDay
			}
		}
		for n, amount := range later {
			if n > 0 {
				pay(monthsAfter(due.DueDate, n), amount, true)
			}
		}
	}
	return out, notes
}

// cashItems are the movements on checking and savings accounts, by date.
func cashItems(in forecastInput, until string, everyday bool) ([]model.PlanItem, []string) {
	all, notes := expectedItems(in, until)
	cards := map[uuid.UUID]bool{}
	for _, a := range in.Accounts {
		cards[a.ID] = a.Type == "creditCard"
	}
	items, charges := []model.PlanItem{}, []model.PlanItem{}
	for _, item := range all {
		if cards[item.AccountID] {
			charges = append(charges, item)
		} else {
			items = append(items, item)
		}
	}
	paid, more := cardPayments(in, charges, until, everyday)
	items = append(items, paid...)
	slices.SortStableFunc(items, func(a, b model.PlanItem) int {
		return cmp.Or(cmp.Compare(a.Date, b.Date), cmp.Compare(a.Amount, b.Amount), cmp.Compare(a.Name, b.Name))
	})
	return items, append(notes, more...)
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
		f := model.AccountForecast{ID: a.ID, Name: a.Name, Balance: a.Balance, Minimum: in.Base.Minimums[a.ID], Balances: make([]float64, days+1), Lowest: math.Inf(1)}
		balance := a.Balance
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
			out.Idle.Due += math.Max(-a.Balance, 0)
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
