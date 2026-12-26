package agenttools

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
)

type overview struct {
	ReadyToAssign float64        `json:"ready_to_assign"`
	ThisMonth     monthSoFar     `json:"this_month"`
	Money         moneyHeld      `json:"money"`
	Accounts      []accountRow   `json:"accounts,omitempty"`
	Overspent     []overspentRow `json:"overspent_categories"`
	ToReview      int            `json:"transactions_to_review"`
}

type monthSoFar struct {
	period
	Income   float64 `json:"income"`
	Spending float64 `json:"spending"`
	// The same days of last month.
	LastMonthSpending float64 `json:"spending_same_days_last_month"`
}

type moneyHeld struct {
	Bank        float64 `json:"bank_accounts"`
	CreditCards float64 `json:"credit_cards"`
	Assets      float64 `json:"investments_and_other_assets"`
}

type accountRow struct {
	Name    string   `json:"name"`
	Type    string   `json:"type"`
	Balance *float64 `json:"balance,omitempty"`
}

type overspentRow struct {
	Name      string  `json:"name"`
	Available float64 `json:"available"`
}

var overviewTool = define("get_overview", "Overview",
	"The state of the budget today: account balances, money ready to assign, this month's income and spending against the same days last month, overspent categories, and how many transactions wait for review. A credit card's balance is negative when money is owed. Loans are listed without a balance.",
	nil, getOverview)

func getOverview(ctx context.Context, r *request, _ struct{}) (any, error) {
	out := overview{Overspent: []overspentRow{}}
	var err error
	if out.ReadyToAssign, err = r.Ready.GetInflowBalance(ctx, r.budgetID); err != nil {
		return nil, err
	}
	out.ReadyToAssign = money(out.ReadyToAssign)

	out.ThisMonth.period = r.thisMonth()
	for _, sum := range []struct {
		to   *float64
		flow model.MoneyFlow
		in   period
	}{
		{&out.ThisMonth.Income, model.MoneyIncome, out.ThisMonth.period},
		{&out.ThisMonth.Spending, model.MoneySpending, out.ThisMonth.period},
		{&out.ThisMonth.LastMonthSpending, model.MoneySpending, out.ThisMonth.previous()},
	} {
		rows, err := r.Data.Summarize(ctx, r.budgetID, model.MoneySummaryQuery{Flow: sum.flow, StartDate: sum.in.Start, EndDate: sum.in.End})
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			*sum.to = money(row.Amount)
		}
	}

	accounts, err := r.Accounts.GetAll(ctx, r.budgetID)
	if err != nil {
		return nil, err
	}
	for _, a := range accounts {
		if a.Closed {
			continue
		}
		row := accountRow{Name: r.names.name(&a.ID), Type: accountType(a.Type)}
		balance := a.Balance
		switch a.Type {
		case "checking", "savings":
			out.Money.Bank = money(out.Money.Bank + balance)
		case "creditCard":
			out.Money.CreditCards = money(out.Money.CreditCards + balance)
		case "asset":
			if a.Value != nil {
				balance = *a.Value
			}
			out.Money.Assets = money(out.Money.Assets + balance)
		}
		// A loan's entries don't add up to what is owed.
		if row.Type != "loan" {
			balance = money(balance)
			row.Balance = &balance
		}
		if !r.totalsOnly {
			out.Accounts = append(out.Accounts, row)
		}
	}

	groups, err := r.Budget.GetAll(ctx, r.today.Format("2006-01"))
	if err != nil {
		return nil, err
	}
	month := r.today.Format("2006-01")
	for _, g := range groups {
		if !shown(g) {
			continue
		}
		for _, c := range g.Categories {
			if left := money(c.Balance[month]); left < 0 {
				out.Overspent = append(out.Overspent, overspentRow{r.names.name(&c.ID), left})
			}
		}
	}

	waiting := model.TransactionStatusUnapproved
	page, err := r.Transactions.GetAllNormalized(ctx, &model.TransactionFilter{Status: &waiting, Limit: 1})
	if err != nil {
		return nil, err
	}
	out.ToReview = page.Total
	return out, nil
}

// shown leaves out the group for Ready to Assign and the one that gathers
// hidden categories.
func shown(g model.CategoryGroup) bool { return !g.IsSystem && !g.Hidden && g.ID != uuid.Nil }
