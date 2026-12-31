package service

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

// lateDays is how long an unseen payment still counts as about to leave. After
// that it's more likely paid from somewhere Pennywise can't see.
const lateDays = 10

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
	// add takes an item that falls in the range, and sends a transfer where its
	// payee says. One that pays a card is left out: the card's statement already
	// says what is due.
	add := func(item model.PlanItem, payee *uuid.UUID) {
		if payee != nil {
			to := in.Base.Transfers[*payee]
			if types[to] == "creditCard" {
				return
			}
			if isCash(types[to]) {
				if item.Amount > 0 {
					item.AccountID, to, item.Amount = to, item.AccountID, -item.Amount
				}
				item.ToAccountID, item.Kind = &to, "rule"
			}
		}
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
	for _, e := range in.Base.Later {
		if types[e.AccountID] == "creditCard" && e.Amount > 0 {
			continue // cardPayments takes it off what the card asks for
		}
		item := model.PlanItem{Date: e.Date, AccountID: e.AccountID, CategoryID: e.CategoryID, Name: e.Name, Amount: e.Amount, Kind: "posted"}
		if other := in.otherHalf(e); other != nil && isCash(types[e.AccountID]) && isCash(types[other.AccountID]) {
			if e.Amount > 0 {
				continue // it's on the half that leaves
			}
			item.ToAccountID = &other.AccountID
		}
		add(item, nil)
	}
	// covered says whether something already entered is the payment expected on
	// a day, and uses it up, so that neither is counted twice. An entry after
	// the range counts too: it says when the payment really comes.
	covered := func(used map[uuid.UUID]bool, on string, before, after int, same func(model.LaterEntry) bool) bool {
		best, off := uuid.Nil, 0
		for _, e := range in.Base.Later {
			d := daysBetween(on, e.Date)
			if used[e.ID] || d < -before || d > after || !same(e) {
				continue
			}
			if best == uuid.Nil || max(d, -d) < off {
				best, off = e.ID, max(d, -d)
			}
		}
		used[best] = best != uuid.Nil
		return best != uuid.Nil
	}
	paidOnce := map[uuid.UUID]bool{}
	rules, lastBill := map[uuid.UUID]model.RecurringTransaction{}, map[uuid.UUID]float64{}
	for _, r := range in.Rules {
		rules[r.ID] = r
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
		item := model.PlanItem{Date: b.DueDate, AccountID: *cmp.Or(b.AccountID, &uuid.Nil), Name: b.Party, Amount: -b.Amount, Kind: "bill", Estimated: b.Estimated}
		var rule model.RecurringTransaction
		if b.RuleID == nil {
			item.BillID = &b.ID
		} else {
			rule = rules[*b.RuleID]
		}
		item.CategoryID = rule.CategoryID
		add(item, rule.PayeeID)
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
			// A tracked one that is entered already will be paid by that entry, as
			// MatchPayments pairs them. A rule that creates its own books it anyway.
			tracked := r.Mode == model.RecurringModeTrack
			if !tracked || string(on) > billed && !covered(paidOnce, string(on), 25, 20, func(e model.LaterEntry) bool {
				return !e.Settles && r.PayeeID != nil && e.PayeeID != nil && *e.PayeeID == *r.PayeeID && e.Total < 0 && math.Abs(e.Total-amount) <= -amount*0.25
			}) {
				item := model.PlanItem{Date: string(on), AccountID: r.AccountID, CategoryID: r.CategoryID, Name: r.Name, Amount: amount, Kind: "rule", Estimated: tracked}
				if amount > 0 {
					item.Kind, item.CategoryID = "income", nil
				}
				add(item, r.PayeeID)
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
			if late && monthsAfter(i.LastDate, n+1) <= in.Today {
				continue
			}
			if covered(paidOnce, on, 15, 15, func(e model.LaterEntry) bool {
				return e.PayeeID != nil && *e.PayeeID == i.PayeeID && e.TransferAccountID == nil && e.Total >= i.Amount/2
			}) {
				continue
			}
			if late {
				on = addDays(in.Today, 1)
			}
			add(model.PlanItem{Date: on, AccountID: i.AccountID, Name: i.Name, Amount: i.Amount, Kind: "income", Estimated: true, Late: late}, nil)
		}
	}

	for _, l := range in.Base.Loans {
		used := map[uuid.UUID]bool{} // one payment can cover several linked loans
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
			if covered(used, on, 15, 15, func(e model.LaterEntry) bool {
				to := e.TransferAccountID
				return to != nil && (*to == l.AccountID || l.SourceID != nil && *to == *l.SourceID) && -e.Total >= amount*0.75
			}) {
				continue
			}
			add(model.PlanItem{Date: on, AccountID: *cmp.Or(l.PayerID, &uuid.Nil), CategoryID: l.CategoryID, Name: l.Name + " EMI", Amount: -amount, Kind: "loan", Estimated: true}, nil)
		}
	}

	for _, e := range in.EMIs {
		if e.Status == "upfront" {
			continue // the purchase itself is on the card
		}
		posted := 0
		for _, i := range e.Instalments {
			if i.Date <= in.Today {
				posted++
			}
		}
		for n := posted; n < e.Months; n++ {
			// Paired as MatchInstalments does.
			if on := monthsAfter(e.FirstDate, n); on > in.Today && !covered(paidOnce, on, 14, 14, func(p model.LaterEntry) bool {
				return p.AccountID == e.Purchase.AccountID && p.ID != e.Purchase.ID && p.TransferAccountID == nil && math.Abs(-p.Total-e.Instalment) < 1
			}) {
				add(model.PlanItem{Date: on, AccountID: e.Purchase.AccountID, CategoryID: e.Purchase.CategoryID, Name: e.Purchase.Payee + " EMI", Amount: -e.Instalment, Kind: "emi"}, nil)
			}
		}
	}

	for _, o := range in.Owed {
		if o.Status != "waiting" || o.DueDate == nil || *o.DueDate < in.Today {
			continue // an overdue one may never come
		}
		add(model.PlanItem{Date: *o.DueDate, AccountID: in.Base.OwedAccounts[o.ID], Name: o.Party, Amount: o.Amount - o.Received, Kind: "owed", Estimated: true}, nil)
	}
	for _, x := range in.Extra {
		add(x, nil) // compareScenario already selected the in-range occurrences.
	}
	if in.Untracked > 0 {
		notes = append(notes, fmt.Sprintf("Left out: %s monthly. Track them under Upcoming bills to count them.", count(in.Untracked, "payment that looks", "payments that look")))
	}
	return items, notes
}

// otherHalf is the entry a transfer moves the same money with on the same day.
func (in forecastInput) otherHalf(e model.LaterEntry) *model.LaterEntry {
	if e.TransferID == nil {
		return nil
	}
	n := slices.IndexFunc(in.Base.Later, func(o model.LaterEntry) bool {
		return o.ID == *e.TransferID && o.Date == e.Date && o.Amount == -e.Amount
	})
	if n < 0 {
		return nil
	}
	return &in.Base.Later[n]
}

func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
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
		owed := -in.balance(a, in.Today)
		due, ok := dues[a.ID]
		closed := in.Base.Closings[a.ID]
		if !ok || closed == "" {
			if owed > 0 {
				notes = append(notes, fmt.Sprintf("%s owes %s. Import a statement to see when it's due.", a.Name, rupees(owed)))
			}
			continue
		}
		payer := in.Base.CardPayers[a.ID]
		assumed := payer == uuid.Nil
		if assumed && in.Base.Main == nil {
			continue
		}
		if assumed {
			payer = *in.Base.Main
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
		// The statement counts payments of any date. Those still to come are
		// taken off below, if they are in the range.
		payments := []model.LaterEntry{}
		for _, e := range in.Base.Later {
			if e.AccountID == a.ID && e.Amount > 0 && (e.TransferAccountID != nil || e.Total == due.Total) {
				payments = append(payments, e)
				due.Paid -= e.Amount
			}
		}
		if len(payments) > 0 && !due.Confirmed {
			due.Remaining, due.Status = paise(math.Max(due.Total-due.Paid, 0)), "due"
		}
		type bill struct {
			on        string
			amount    float64
			estimated bool
		}
		bills := []bill{}
		if due.Status != "paid" && daysBetween(due.DueDate, in.Today) <= lateDays {
			bills = append(bills, bill{due.DueDate, due.Remaining, false})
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
		for _, e := range in.Base.Later {
			if refund := e.AccountID == a.ID && e.Amount > 0 && !slices.Contains(payments, e); refund && e.Date <= until {
				later[cycle(e.Date)] -= e.Amount
			}
		}
		if perDay := in.Base.Everyday[a.ID]; everyday && perDay > 0 {
			for day := addDays(in.Today, 1); day <= until; day = addDays(day, 1) {
				later[cycle(day)] += perDay
			}
		}
		for n, amount := range later {
			if n > 0 {
				bills = append(bills, bill{monthsAfter(due.DueDate, n), amount, true})
			}
		}
		slices.SortFunc(bills, func(x, y bill) int { return cmp.Compare(x.on, y.on) })
		// A payment entered ahead pays the first bill due around its day or
		// after, and an older one only with what is left.
		for _, e := range payments {
			if e.Date > until {
				continue
			}
			left := e.Amount
			for _, older := range []bool{false, true} {
				for n := range bills {
					b := &bills[n]
					if older || daysBetween(max(b.on, in.Today), e.Date) <= lateDays {
						paid := math.Max(math.Min(left, b.amount), 0)
						b.amount, left = b.amount-paid, left-paid
					}
				}
			}
		}
		for _, b := range bills {
			pay(b.on, b.amount, b.estimated)
		}
	}
	return out, notes
}

// cashItems are the movements on checking and savings accounts, by date.
func cashItems(in forecastInput, until string, everyday bool) ([]model.PlanItem, []string) {
	items, notes := expectedItems(in, until)
	paid, more := cardPayments(in, items, until, everyday)
	items = slices.DeleteFunc(items, func(item model.PlanItem) bool {
		return slices.ContainsFunc(in.Accounts, func(a model.Account) bool { return a.ID == item.AccountID && a.Type == "creditCard" })
	})
	items = append(items, paid...)
	slices.SortStableFunc(items, func(a, b model.PlanItem) int {
		return cmp.Or(cmp.Compare(a.Date, b.Date), cmp.Compare(a.Amount, b.Amount), cmp.Compare(a.Name, b.Name))
	})
	return items, append(notes, more...)
}
