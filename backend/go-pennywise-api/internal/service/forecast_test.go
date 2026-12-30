package service

import (
	"slices"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func account(name, kind string, balance float64) model.Account {
	return model.Account{ID: uuid.New(), Name: name, Type: kind, Balance: balance}
}

func names(items []model.PlanItem) map[string]string {
	out := map[string]string{}
	for _, i := range items {
		out[i.Name] = i.Date
	}
	return out
}

// The household has plenty, but the account that pays runs out before payday.
func TestForecastWarnsWhenOneAccountRunsShort(t *testing.T) {
	salary, savings := account("Salary", "checking", 20000), account("Savings", "savings", 200000)
	pay := uuid.New()
	in := forecastInput{Today: "2026-06-10", Accounts: []model.Account{salary, savings},
		Bills: []model.Bill{
			{ID: uuid.New(), Party: "Rent", AccountID: &salary.ID, DueDate: "2026-06-15", Amount: 25000, Status: "upcoming"},
			{ID: uuid.New(), Party: "Power", DueDate: "2026-06-12", Amount: 2000, Status: "upcoming"},
			{ID: uuid.New(), Party: "Paid", AccountID: &salary.ID, DueDate: "2026-06-12", Amount: 9000, Status: "paid"},
			{ID: uuid.New(), Party: "Ancient", AccountID: &salary.ID, DueDate: "2026-05-12", Amount: 9000, Status: "unconfirmed"},
		},
		Base: model.ForecastBase{Main: &salary.ID, Minimums: map[uuid.UUID]float64{salary.ID: 1000},
			Income:     []model.UsualIncome{{PayeeID: pay, Name: "Employer", AccountID: salary.ID, Amount: 90000, LastDate: "2026-05-30"}},
			Categories: []model.PlanCategory{{ID: uuid.New(), Name: "Trip", Available: 50000}}},
	}
	f := project(in, "2026-07-10", false)
	short := f.Accounts[0].Short
	require.NotNil(t, short)
	require.Equal(t, "2026-06-15", short.Date)
	require.Equal(t, "2026-06-30", short.NextIncome)
	require.Equal(t, -7000., short.Balance)
	require.Equal(t, 8000., short.Amount, "back up to the minimum")
	require.Equal(t, []string{"Rent", "Power"}, []string{short.Items[0].Name, short.Items[1].Name})
	require.True(t, short.Items[1].Assumed)
	require.Equal(t, &model.TransferIdea{FromID: savings.ID, From: "Savings", Amount: 8000, By: "2026-06-15"}, short.Transfer)
	require.Nil(t, f.Accounts[1].Short)
	require.Equal(t, 83000., f.Accounts[0].Balances[30])
	require.Equal(t, model.IdleCash{Spare: 200000, Reserved: 50000, Due: 8000, Amount: 142000}, f.Idle)
	require.Len(t, f.Notes, 1)
}

func TestForecastCountsEachPaymentOnce(t *testing.T) {
	bank, card := account("Bank", "checking", 100000), account("Card", "creditCard", -8000)
	cardPayee, tracked, cardBill := uuid.New(), uuid.New(), uuid.New()
	food := uuid.New()
	in := forecastInput{Today: "2026-06-10", Accounts: []model.Account{bank, card},
		// The tracked rule's near date is already a bill.
		Bills: []model.Bill{{ID: uuid.New(), RuleID: &tracked, Party: "Internet", AccountID: &bank.ID, DueDate: "2026-06-20", Amount: 1100, Status: "upcoming"}},
		Rules: []model.RecurringTransaction{
			{ID: tracked, Name: "Internet", AccountID: bank.ID, Amount: -1000, Frequency: "MONTHLY", IntervalCount: 1, NextDate: "2026-06-20", Mode: "track"},
			{ID: cardBill, Name: "Card payment", AccountID: bank.ID, PayeeID: &cardPayee, Amount: -5000, Frequency: "MONTHLY", IntervalCount: 1, NextDate: "2026-06-25", Mode: "create"},
			{ID: uuid.New(), Name: "Streaming", AccountID: card.ID, CategoryID: &food, Amount: -500, Frequency: "MONTHLY", IntervalCount: 1, NextDate: "2026-06-12", Mode: "create"},
		},
		Cards: []model.CardDue{{AccountID: card.ID, Card: "Card", DueDate: "2026-06-18", Total: 5000, Remaining: 5000, Status: "due"}},
		EMIs: []model.EMIPlan{
			{Status: "converted", Months: 3, Instalment: 700, FirstDate: "2026-05-15", Purchase: model.ExpectedTransaction{AccountID: card.ID, Payee: "Phone"}, Instalments: make([]model.ExpectedTransaction, 1)},
			{Status: "upfront", Months: 3, Instalment: 900, FirstDate: "2026-06-15", Purchase: model.ExpectedTransaction{AccountID: card.ID, Payee: "Sofa"}},
		},
		Base: model.ForecastBase{Main: &bank.ID, Transfers: map[uuid.UUID]uuid.UUID{cardPayee: card.ID}, CardPayers: map[uuid.UUID]uuid.UUID{card.ID: bank.ID},
			Closings: map[uuid.UUID]string{card.ID: "2026-05-28"}},
	}
	f := project(in, "2026-09-08", false)
	var cards []float64
	internet := []string{}
	for _, i := range f.Items {
		require.Equal(t, bank.ID, i.AccountID)
		switch i.Kind {
		case "card":
			cards = append(cards, i.Amount)
		case "bill", "rule":
			internet = append(internet, i.Name+" "+i.Date)
			require.Equal(t, -1100., i.Amount, "later ones follow the bill")
		}
	}
	require.Equal(t, []string{"Internet 2026-06-20", "Internet 2026-07-20", "Internet 2026-08-20"}, internet)
	// This statement; then what's been spent since, one Streaming and one
	// instalment; then the last instalment and Streaming.
	require.Equal(t, []float64{-5000, -(3000 + 500 + 700), -(500 + 700)}, cards)
}

func TestForecastMovesTransfersToBothAccounts(t *testing.T) {
	a, b := account("A", "checking", 10000), account("B", "savings", 0)
	to := uuid.New()
	f := project(forecastInput{Today: "2026-06-10", Accounts: []model.Account{a, b},
		Rules: []model.RecurringTransaction{{ID: uuid.New(), Name: "Save", AccountID: a.ID, PayeeID: &to, Amount: -4000, Frequency: "MONTHLY", IntervalCount: 1, NextDate: "2026-06-12", Mode: "create"}},
		Base:  model.ForecastBase{Main: &a.ID, Transfers: map[uuid.UUID]uuid.UUID{to: b.ID}, Everyday: map[uuid.UUID]float64{a.ID: 10}},
	}, "2026-07-10", true)
	require.Equal(t, 6000.-300, f.Accounts[0].Balances[30])
	require.Equal(t, 4000., f.Accounts[1].Balances[30])
}

func TestForecastLoansUseTheTermsOfTheDate(t *testing.T) {
	a := account("A", "checking", 100000)
	loan := model.LoanDue{AccountID: uuid.New(), Name: "Home", PayerID: &a.ID, LastDate: "2026-06-05"}
	loan.Terms = append(loan.Terms, struct {
		From   string  `json:"from"`
		Amount float64 `json:"amount"`
	}{"2024-01-01", 10000}, struct {
		From   string  `json:"from"`
		Amount float64 `json:"amount"`
	}{"2026-08-01", 12000})
	items, _ := expectedItems(forecastInput{Today: "2026-06-10", Accounts: []model.Account{a}, Base: model.ForecastBase{Main: &a.ID, Loans: []model.LoanDue{loan}}}, "2026-08-30")
	require.Equal(t, []float64{-10000, -12000}, []float64{items[0].Amount, items[1].Amount})
	require.Equal(t, map[string]string{"Home EMI": "2026-08-05"}, names(items))
}

func TestPreviewMonths(t *testing.T) {
	bank := account("Bank", "checking", 0)
	rent, trip, food, once := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	in := forecastInput{Today: "2026-06-10", Accounts: []model.Account{bank},
		Rules: []model.RecurringTransaction{
			{ID: uuid.New(), Name: "Rent", AccountID: bank.ID, CategoryID: &rent, Amount: -20000, Frequency: "MONTHLY", IntervalCount: 1, NextDate: "2026-07-01", Mode: "create"},
			{ID: uuid.New(), Name: "Pay", AccountID: bank.ID, Amount: 50000, Frequency: "MONTHLY", IntervalCount: 1, NextDate: "2026-06-30", Mode: "create"},
		},
		Bills: []model.Bill{{ID: once, Party: "Wedding gift", DueDate: "2026-08-10", Amount: 7000, Status: "upcoming"}},
		Base: model.ForecastBase{Main: &bank.ID, ReadyToAssign: 500, Categories: []model.PlanCategory{
			// The target and the rule are the same rent.
			{ID: rent, Name: "Rent", Usual: 20000, Goal: &model.CategoryGoal{Type: "NEED", Target: 20000, CreationMonth: "2026-01"}, Assigned: map[string]float64{"2026-07": 15000}},
			{ID: trip, Name: "Trip", Available: 4000, Goal: &model.CategoryGoal{Type: "TBD", Target: 10000, TargetMonth: "2026-08", CreationMonth: "2026-01"}},
			{ID: food, Name: "Food", Available: -300, Usual: 6000},
		}},
	}
	got := previewMonths(in, 3)
	require.Equal(t, 500., got.ReadyToAssign)
	july, august, september := got.Months[0], got.Months[1], got.Months[2]
	require.Equal(t, "2026-07", july.Month)
	require.Equal(t, 50000., july.Income)
	require.Equal(t, 15000., july.Assigned)
	require.Equal(t, 20000.+3000+6300, july.Needed)
	require.Equal(t, 5000.+3000+6300, july.ToAssign)
	require.Equal(t, 20000.+3000+6000+7000, august.Needed, "the overspending is made good once")
	require.Equal(t, 26000., september.Needed, "the trip is funded")
}

// posted is an entry dated after today. Account.Balance has it in already.
func posted(a model.Account, date string, amount float64) model.LaterEntry {
	return model.LaterEntry{ID: uuid.New(), AccountID: a.ID, Name: "Entered", Date: date, Amount: amount, Total: amount}
}

func TestForecastStartsFromTodaysBalance(t *testing.T) {
	a := account("A", "checking", 1000+9000-300)
	in := forecastInput{Today: "2026-06-10", Accounts: []model.Account{a}, Base: model.ForecastBase{
		Minimums: map[uuid.UUID]float64{a.ID: 2000},
		Later:    []model.LaterEntry{posted(a, "2026-07-20", 9000), posted(a, "2026-06-15", -300)},
	}}
	f := project(in, "2026-07-10", false)
	got := f.Accounts[0]
	require.Equal(t, 1000., got.Balance)
	require.Equal(t, []float64{1000, 1000, 700, 700}, []float64{got.Balances[0], got.Balances[4], got.Balances[5], got.Balances[30]})
	require.Equal(t, []any{"2026-06-10", 1300., ""}, []any{got.Short.Date, got.Short.Amount, got.Short.NextIncome}, "the deposit is after the range")
	require.Len(t, f.Items, 1)
	require.Equal(t, "posted", f.Items[0].Kind)

	// A longer range reaches the deposit, and it ends the shortfall.
	got = project(in, "2026-08-09", false).Accounts[0]
	require.Equal(t, []float64{700, 9700, 9700}, []float64{got.Balances[39], got.Balances[40], got.Balances[60]})
	require.Equal(t, "2026-07-20", got.Short.NextIncome)
	require.Len(t, got.Short.Items, 1)

	side := scenarioSide(in, model.Goals{}, "2026-07-10")
	require.Equal(t, []float64{1000, 700}, []float64{side.Balances[0], side.Balances[30]})
}

func TestForecastMovesAnEnteredTransferOnce(t *testing.T) {
	a, b := account("A", "checking", 6000), account("B", "savings", 4000)
	out, in := posted(a, "2026-06-15", -4000), posted(b, "2026-06-15", 4000)
	out.TransferID, in.TransferID = &in.ID, &out.ID
	out.TransferAccountID, in.TransferAccountID = &b.ID, &a.ID
	input := forecastInput{Today: "2026-06-10", Accounts: []model.Account{a, b}, Base: model.ForecastBase{Later: []model.LaterEntry{in, out}}}
	check := func(items int) {
		t.Helper()
		f := project(input, "2026-07-10", false)
		require.Len(t, f.Items, items)
		require.Equal(t, []float64{10000, 6000}, []float64{f.Accounts[0].Balances[4], f.Accounts[0].Balances[5]})
		require.Equal(t, []float64{0, 4000}, []float64{f.Accounts[1].Balances[4], f.Accounts[1].Balances[5]})
	}
	check(1)
	// Halves that no longer agree still each move their own account.
	input.Base.Later[0].TransferID, input.Base.Later[1].TransferID = nil, nil
	check(2)
}

func TestForecastCountsEnteredPaymentsOnce(t *testing.T) {
	a := account("A", "checking", 0)
	shop, employer, loan := uuid.New(), uuid.New(), uuid.New()
	pay := func(date string, amount float64, payee uuid.UUID) model.LaterEntry {
		e := posted(a, date, amount)
		e.PayeeID = &payee
		return e
	}
	emi := posted(a, "2026-07-06", -5000)
	emi.TransferAccountID = &loan
	due := model.LoanDue{AccountID: loan, Name: "Home", PayerID: &a.ID, LastDate: "2026-06-05"}
	due.Terms = append(due.Terms, struct {
		From   string  `json:"from"`
		Amount float64 `json:"amount"`
	}{"2024-01-01", 5000})
	settled := pay("2026-07-01", -1000, shop)
	settled.Settles = true
	in := forecastInput{Today: "2026-06-10", Accounts: []model.Account{a},
		Bills: []model.Bill{{ID: uuid.New(), Party: "Fee", AccountID: &a.ID, DueDate: "2026-06-30", Amount: 1000, Status: "paid"}},
		Rules: []model.RecurringTransaction{{ID: uuid.New(), Name: "Internet", AccountID: a.ID, PayeeID: &shop, Amount: -1000, Frequency: "MONTHLY", IntervalCount: 1, NextDate: "2026-07-20", Mode: "track"}},
		Base: model.ForecastBase{Main: &a.ID,
			Income: []model.UsualIncome{{PayeeID: employer, Name: "Employer", AccountID: a.ID, Amount: 50000, LastDate: "2026-05-30"}},
			Loans:  []model.LoanDue{due},
			Later:  []model.LaterEntry{settled, pay("2026-07-22", -1050, shop), pay("2026-07-02", 52000, employer), pay("2026-07-03", 200, employer), emi},
		},
	}
	items, _ := expectedItems(in, "2026-08-31")
	got := map[string][]string{}
	for _, i := range items {
		got[i.Kind] = append(got[i.Kind], i.Date)
	}
	require.Equal(t, map[string][]string{
		"posted": {"2026-07-01", "2026-07-22", "2026-07-02", "2026-07-03", "2026-07-06"},
		"rule":   {"2026-08-20"},
		"income": {"2026-07-30", "2026-08-30"},
		"loan":   {"2026-08-05"},
	}, got)

	// A rule that creates its own books it whatever else is entered.
	in.Rules[0].Mode = "create"
	items, _ = expectedItems(in, "2026-07-31")
	require.True(t, slices.ContainsFunc(items, func(i model.PlanItem) bool { return i.Kind == "rule" && i.Date == "2026-07-20" }))
}

func TestForecastCardsWithEntriesAhead(t *testing.T) {
	// Owes 8000 today: 5000 on the statement and 3000 since.
	bank, card := account("Bank", "checking", 0), account("Card", "creditCard", 0)
	base := model.ForecastBase{Main: &bank.ID, CardPayers: map[uuid.UUID]uuid.UUID{card.ID: bank.ID}, Closings: map[uuid.UUID]string{card.ID: "2026-05-28"}}
	run := func(until string, later ...model.LaterEntry) (map[string]float64, model.Forecast) {
		in := forecastInput{Today: "2026-06-10", Base: base}
		in.Base.Later = later
		b, c, paid := bank, card, 0.
		b.Balance, c.Balance = 20000, -8000
		for _, e := range later {
			if e.AccountID == bank.ID {
				b.Balance += e.Amount
			} else {
				c.Balance += e.Amount
				if e.Amount > 0 && e.TransferAccountID != nil {
					paid += e.Amount // as the card_dues view counts it
				}
			}
		}
		status := "due"
		if paid >= 5000 {
			status = "paid"
		}
		in.Accounts = []model.Account{b, c}
		if base.Closings[card.ID] != "" {
			in.Cards = []model.CardDue{{AccountID: card.ID, DueDate: "2026-06-18", Total: 5000, Paid: paid, Remaining: max(5000-paid, 0), Status: status}}
		}
		f := project(in, until, false)
		out := map[string]float64{}
		for _, i := range f.Items {
			out[i.Date] += i.Amount
		}
		return out, f
	}
	payment := func(date string, amount float64) []model.LaterEntry {
		from, to := posted(bank, date, -amount), posted(card, date, amount)
		from.TransferID, to.TransferID = &to.ID, &from.ID
		from.TransferAccountID, to.TransferAccountID = &card.ID, &bank.ID
		return []model.LaterEntry{from, to}
	}
	july := "2026-07-31"
	got, _ := run(july)
	require.Equal(t, map[string]float64{"2026-06-18": -5000, "2026-07-18": -3000}, got)
	got, _ = run(july, payment("2026-06-16", 5000)...)
	require.Equal(t, map[string]float64{"2026-06-16": -5000, "2026-07-18": -3000}, got)
	got, _ = run(july, payment("2026-07-15", 3000)...)
	require.Equal(t, map[string]float64{"2026-06-18": -5000, "2026-07-15": -3000}, got, "it pays July's bill")
	got, _ = run(july, payment("2026-08-05", 8000)...)
	require.Equal(t, map[string]float64{"2026-06-18": -5000, "2026-07-18": -3000}, got, "a payment after the range settles nothing in it")
	got, _ = run("2026-08-31", posted(card, "2026-07-05", -700), posted(card, "2026-06-20", 100))
	require.Equal(t, map[string]float64{"2026-06-18": -5000, "2026-07-18": -2900, "2026-08-18": -700}, got, "a purchase falls due with its own statement")

	// With no statement, all that is owed by the end of the range needs paying.
	base.Closings = nil
	_, f := run(july, append(payment("2026-06-16", 5000), posted(card, "2026-09-01", -900))...)
	require.Equal(t, 3000., f.Idle.Due)
}

func TestForecastInstalmentsEnteredAhead(t *testing.T) {
	card := account("Card", "creditCard", -700)
	ahead := posted(card, "2026-08-16", -700)
	in := forecastInput{Today: "2026-06-10", Accounts: []model.Account{card},
		EMIs: []model.EMIPlan{{Status: "converted", Months: 4, Instalment: 700, FirstDate: "2026-05-15", Purchase: model.ExpectedTransaction{ID: uuid.New(), AccountID: card.ID, Payee: "Phone"},
			Instalments: []model.ExpectedTransaction{{Date: "2026-05-15"}, {Date: "2026-08-16"}}}},
		Base: model.ForecastBase{Later: []model.LaterEntry{ahead}},
	}
	items, _ := expectedItems(in, "2026-12-31")
	var dates []string
	for _, i := range items {
		dates = append(dates, i.Kind+" "+i.Date)
	}
	require.Equal(t, []string{"posted 2026-08-16", "emi 2026-06-15", "emi 2026-07-15"}, dates)
}

func TestPlannedMoneyWithEntriesAhead(t *testing.T) {
	bank := account("Bank", "checking", 0)
	trip := uuid.New()
	spend := func(date string, amount float64) model.LaterEntry {
		e := posted(bank, date, amount)
		e.CategoryID = &trip
		return e
	}
	in := forecastInput{Today: "2026-06-10", Accounts: []model.Account{bank}, Base: model.ForecastBase{
		// June's 400 is off Available already, and the pay is in Ready to Assign.
		ReadyToAssign: 9000, Categories: []model.PlanCategory{{ID: trip, Name: "Trip", Available: 1000, Assigned: map[string]float64{"2026-07": 500}}},
		Later: []model.LaterEntry{spend("2026-06-20", -400), spend("2026-07-05", -300), posted(bank, "2026-07-01", 9000)},
	}}
	require.Equal(t, 1200., reserved(in, "2026-07-10", false))
	july := previewMonths(in, 1).Months[0]
	require.Equal(t, []float64{0, 300, 500}, []float64{july.Income, july.Needed, july.Assigned})
}
