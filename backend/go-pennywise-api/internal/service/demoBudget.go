package service

import (
	"fmt"
	"math"
	"math/rand"
	"time"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

const (
	demoGoogleID   = "pennywise-demo-user"
	demoUserEmail  = "demo@pennywise.local"
	demoUserName   = "Demo User"
	demoBudgetName = "Demo Budget"

	demoInflowCategory = "Inflow: Ready to Assign"
	demoStartingBal    = "Starting Balance"

	demoCheckingAccount   = "HDFC Checking"
	demoSavingsAccount    = "SBI Savings"
	demoCreditCardAccount = "ICICI Credit Card"

	demoCCTransferPayee = "Transfer : " + demoCreditCardAccount

	// number of past months to seed in addition to the current month
	demoSeedMonths = 11
)

func demoTemplateGroups() []model.BudgetTemplateGroup {
	return []model.BudgetTemplateGroup{
		{Name: "Bills", Categories: []model.BudgetTemplateCategory{
			{Name: "Rent"}, {Name: "Electricity"}, {Name: "Internet"}, {Name: "Phone"},
		}},
		{Name: "Food", Categories: []model.BudgetTemplateCategory{
			{Name: "Groceries"}, {Name: "Dining Out"}, {Name: "Coffee"},
		}},
		{Name: "Transport", Categories: []model.BudgetTemplateCategory{
			{Name: "Fuel"}, {Name: "Cab & Metro"},
		}},
		{Name: "Lifestyle", Categories: []model.BudgetTemplateCategory{
			{Name: "Shopping"}, {Name: "Entertainment"}, {Name: "Subscriptions"},
		}},
		{Name: "Health", Categories: []model.BudgetTemplateCategory{
			{Name: "Gym"}, {Name: "Medical"},
		}},
		{Name: "Savings Goals", Categories: []model.BudgetTemplateCategory{
			{Name: "Emergency Fund"}, {Name: "Vacation"},
		}},
	}
}

func demoAccounts() []model.Account {
	return []model.Account{
		{Name: demoCheckingAccount, Type: "checking"},
		{Name: demoSavingsAccount, Type: "savings"},
		{Name: demoCreditCardAccount, Type: "creditCard"},
	}
}

func demoPayeeNames() []string {
	return []string{
		"Employer Inc.", "Landlord", "BigBasket", "Swiggy", "Zomato", "Amazon",
		"Netflix", "Uber", "Indian Oil", "Blue Tokai Coffee", "Apollo Pharmacy",
		"Cult Fitness", "Airtel", "Tata Power",
	}
}

// demoMonthlyBudgeted totals ~56,700 against a 75,000 salary so Ready to
// Assign stays positive every month.
func demoMonthlyBudgeted() map[string]float64 {
	return map[string]float64{
		"Rent":           18000,
		"Electricity":    1500,
		"Internet":       1000,
		"Phone":          500,
		"Groceries":      9000,
		"Dining Out":     4000,
		"Coffee":         1500,
		"Fuel":           2500,
		"Cab & Metro":    1500,
		"Shopping":       5000,
		"Entertainment":  1000,
		"Subscriptions":  700,
		"Gym":            1500,
		"Medical":        1000,
		"Emergency Fund": 5000,
		"Vacation":       3000,
	}
}

// demoTxn is a transaction spec with names instead of IDs; category == ""
// means no category (budget transfers and the credit card starting balance).
type demoTxn struct {
	date     model.Date
	payee    string
	category string
	account  string
	amount   float64
}

// generateDemoTransactions produces a rolling 12 months of transactions
// relative to now. The RNG is fixed-seeded so the dataset is deterministic
// for a given day.
func generateDemoTransactions(now time.Time) []demoTxn {
	rng := rand.New(rand.NewSource(42))
	var txns []demoTxn

	monthStart := func(offset int) time.Time {
		return time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -offset, 0)
	}
	add := func(month time.Time, day int, payee, category, account string, amount float64) {
		date := time.Date(month.Year(), month.Month(), day, 0, 0, 0, 0, time.UTC)
		if date.After(now) {
			return
		}
		txns = append(txns, demoTxn{
			date:     model.Date(date.Format("2006-01-02")),
			payee:    payee,
			category: category,
			account:  account,
			amount:   amount,
		})
	}
	spend := func(min, max float64) float64 {
		return -math.Round(min + rng.Float64()*(max-min))
	}

	// starting balances in the oldest month; the credit card balance is
	// negative so it must not use the inflow category
	oldest := monthStart(demoSeedMonths)
	add(oldest, 1, demoStartingBal, demoInflowCategory, demoCheckingAccount, 50000)
	add(oldest, 1, demoStartingBal, demoInflowCategory, demoSavingsAccount, 150000)
	add(oldest, 1, demoStartingBal, "", demoCreditCardAccount, -12000)

	for offset := demoSeedMonths; offset >= 0; offset-- {
		month := monthStart(offset)

		add(month, 1, "Employer Inc.", demoInflowCategory, demoCheckingAccount, 75000)

		add(month, 2, "Landlord", "Rent", demoCheckingAccount, -18000)
		add(month, 8, "Tata Power", "Electricity", demoCheckingAccount, spend(800, 1400))
		add(month, 5, "Airtel", "Internet", demoCheckingAccount, -999)
		add(month, 5, "Airtel", "Phone", demoCheckingAccount, -499)
		add(month, 15, "Netflix", "Subscriptions", demoCheckingAccount, -649)
		add(month, 3, "Cult Fitness", "Gym", demoCheckingAccount, -1500)

		for i := 0; i < 10; i++ {
			day := 2 + rng.Intn(27)
			add(month, day, "BigBasket", "Groceries", demoCheckingAccount, spend(1500, 2600))
		}
		for i := 0; i < 16; i++ {
			payee := "Swiggy"
			account := demoCheckingAccount
			if i%2 == 0 {
				payee = "Zomato"
				account = demoCreditCardAccount
			}
			add(month, 2+rng.Intn(26), payee, "Dining Out", account, spend(250, 900))
		}
		for i := 0; i < 26; i++ {
			add(month, 2+rng.Intn(26), "Blue Tokai Coffee", "Coffee", demoCheckingAccount, spend(180, 350))
		}
		for i := 0; i < 4; i++ {
			day := 2 + rng.Intn(27)
			add(month, day, "Indian Oil", "Fuel", demoCheckingAccount, spend(1000, 1400))
		}
		for i := 0; i < 12; i++ {
			add(month, 2+rng.Intn(26), "Uber", "Cab & Metro", demoCheckingAccount, spend(120, 450))
		}
		for i := 0; i < 4; i++ {
			add(month, 5+rng.Intn(20), "Amazon", "Shopping", demoCreditCardAccount, spend(800, 4500))
		}
		for i := 0; i < 3; i++ {
			add(month, 12+rng.Intn(10), "Apollo Pharmacy", "Medical", demoCheckingAccount, spend(300, 1200))
		}

		// monthly credit card payment from checking to the card
		add(month, 28, demoCCTransferPayee, "", demoCheckingAccount, -8000)
	}

	return txns
}

// demoPayeeRule maps a UPI handle / bank narration string to a payee and
// category, showcasing the rule-based half of transaction classification.
type demoPayeeRule struct {
	matchString string
	matchType   string // EXACT or PATTERN
	payee       string
	category    string
}

func demoPayeeRules() []demoPayeeRule {
	return []demoPayeeRule{
		{"swiggy@icici", "EXACT", "Swiggy", "Dining Out"},
		{"zomato-order@paytm", "EXACT", "Zomato", "Dining Out"},
		{"netflix@hdfcbank", "EXACT", "Netflix", "Subscriptions"},
		{"cult.fit@hdfcbank", "EXACT", "Cult Fitness", "Gym"},
		{"airtel@payu", "EXACT", "Airtel", "Internet"},
		{"%bigbasket%", "PATTERN", "BigBasket", "Groceries"},
		{"%blue tokai%", "PATTERN", "Blue Tokai Coffee", "Coffee"},
		{"%uber india%", "PATTERN", "Uber", "Cab & Metro"},
	}
}

// seedTxnRow is a fully resolved transactions row ready for bulk COPY.
type seedTxnRow struct {
	id                    uuid.UUID
	date                  string
	payeeID               uuid.UUID
	categoryID            *uuid.UUID
	accountID             uuid.UUID
	amount                float64
	transferAccountID     *uuid.UUID
	transferTransactionID *uuid.UUID
}

// seedMonthlyRow is a monthly_budgets row ready for bulk COPY.
type seedMonthlyRow struct {
	month      string
	categoryID uuid.UUID
	budgeted   float64
}

// buildDemoSeedRows resolves the generated specs into insertable rows,
// expanding the credit card payments into linked transfer pairs (what
// the transaction services would do). Category balances aren't
// stored, so nothing else needs working out.
func buildDemoSeedRows(
	now time.Time,
	payeeIDs, accountIDs, categoryIDs map[string]uuid.UUID,
) ([]seedTxnRow, error) {
	var rows []seedTxnRow

	for _, spec := range generateDemoTransactions(now) {
		payeeID, ok := payeeIDs[spec.payee]
		if !ok {
			return nil, fmt.Errorf("demo seed; payee %q not found", spec.payee)
		}
		accountID, ok := accountIDs[spec.account]
		if !ok {
			return nil, fmt.Errorf("demo seed; account %q not found", spec.account)
		}
		row := seedTxnRow{
			id:        uuid.New(),
			date:      string(spec.date),
			payeeID:   payeeID,
			accountID: accountID,
			amount:    spec.amount,
		}
		if spec.category != "" {
			categoryID, ok := categoryIDs[spec.category]
			if !ok {
				return nil, fmt.Errorf("demo seed; category %q not found", spec.category)
			}
			row.categoryID = &categoryID
		}

		if spec.payee == demoCCTransferPayee {
			// budget transfer: counterpart inflow on the card, both sides linked
			ccAccountID, ok := accountIDs[demoCreditCardAccount]
			if !ok {
				return nil, fmt.Errorf("demo seed; account %q not found", demoCreditCardAccount)
			}
			sourcePayeeID, ok := payeeIDs["Transfer : "+spec.account]
			if !ok {
				return nil, fmt.Errorf("demo seed; payee %q not found", "Transfer : "+spec.account)
			}
			counterpart := seedTxnRow{
				id:                    uuid.New(),
				date:                  row.date,
				payeeID:               sourcePayeeID,
				accountID:             ccAccountID,
				amount:                -spec.amount,
				transferAccountID:     &row.accountID,
				transferTransactionID: &row.id,
			}
			row.transferAccountID = &ccAccountID
			row.transferTransactionID = &counterpart.id
			rows = append(rows, row, counterpart)
			continue
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// buildDemoMonthlyRows produces the monthly_budgets rows: the fixed budgeted
// amounts for every seeded month.
func buildDemoMonthlyRows(
	now time.Time,
	categoryIDs map[string]uuid.UUID,
) ([]seedMonthlyRow, error) {
	var rows []seedMonthlyRow
	for offset := demoSeedMonths; offset >= 0; offset-- {
		monthKey := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).
			AddDate(0, -offset, 0).
			Format("2006-01")
		for name, budgeted := range demoMonthlyBudgeted() {
			categoryID, ok := categoryIDs[name]
			if !ok {
				return nil, fmt.Errorf("demo seed; budgeted category %q not found", name)
			}
			rows = append(rows, seedMonthlyRow{month: monthKey, categoryID: categoryID, budgeted: budgeted})
		}
	}
	return rows, nil
}
