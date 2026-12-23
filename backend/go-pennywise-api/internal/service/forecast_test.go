package service

import (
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
