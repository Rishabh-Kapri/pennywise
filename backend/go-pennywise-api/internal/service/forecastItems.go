package service

import (
	"cmp"
	"fmt"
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
			if r.Mode != model.RecurringModeTrack || string(on) > billed {
				item := model.PlanItem{Date: string(on), AccountID: r.AccountID, CategoryID: r.CategoryID, Name: r.Name, Amount: amount, Kind: "rule", Estimated: r.Mode == model.RecurringModeTrack}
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
			if late {
				on = addDays(in.Today, 1)
			}
			add(model.PlanItem{Date: on, AccountID: i.AccountID, Name: i.Name, Amount: i.Amount, Kind: "income", Estimated: true, Late: late}, nil)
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
			add(model.PlanItem{Date: on, AccountID: *cmp.Or(l.PayerID, &uuid.Nil), CategoryID: l.CategoryID, Name: l.Name + " EMI", Amount: -amount, Kind: "loan", Estimated: true}, nil)
		}
	}

	for _, e := range in.EMIs {
		if e.Status == "upfront" {
			continue // the purchase itself is on the card
		}
		for n := len(e.Instalments); n < e.Months; n++ {
			if on := monthsAfter(e.FirstDate, n); on > in.Today {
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
		owed := paise(-a.Balance)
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
