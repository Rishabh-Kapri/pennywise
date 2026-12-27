package service

import (
	"math"
	"sort"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

// grouped holds one V per ID, in the order the IDs first came up.
type grouped[V any] struct {
	byID  map[uuid.UUID]*V
	order []uuid.UUID
}

func (g *grouped[V]) get(id uuid.UUID, create func() V) *V {
	if v, ok := g.byID[id]; ok {
		return v
	}
	if g.byID == nil {
		g.byID = map[uuid.UUID]*V{}
	}
	v := create()
	g.byID[id] = &v
	g.order = append(g.order, id)
	return &v
}

func (g *grouped[V]) values() []V {
	out := make([]V, 0, len(g.order))
	for _, id := range g.order {
		out = append(out, *g.byID[id])
	}
	return out
}

// assembleSpendingReport sums the months and groups rows per category group. Totals are
// ABS of the summed amounts (legacy reports behavior); zero rows are
// dropped and groups/categories sorted by total desc.
func assembleSpendingReport(rows []model.ExpenseRow) *model.SpendingReport {
	var categories grouped[model.ExpenseRow]
	for _, row := range rows {
		categories.get(row.CategoryID, func() model.ExpenseRow {
			return model.ExpenseRow{
				GroupID: row.GroupID, GroupName: row.GroupName, CategoryID: row.CategoryID, CategoryName: row.CategoryName,
			}
		}).Net += row.Net
	}

	var groups grouped[model.SpendingGroupReport]
	for _, row := range categories.values() {
		total := math.Abs(paise(row.Net))
		if total == 0 {
			continue
		}
		group := groups.get(row.GroupID, func() model.SpendingGroupReport {
			return model.SpendingGroupReport{CategoryGroupID: row.GroupID, Name: row.GroupName}
		})
		group.Categories = append(group.Categories, model.SpendingCategoryReport{
			CategoryID: row.CategoryID,
			Name:       row.CategoryName,
			Total:      total,
		})
		group.Total += total
	}

	report := &model.SpendingReport{Groups: groups.values()}
	for _, group := range report.Groups {
		sort.Slice(group.Categories, func(i, j int) bool {
			return group.Categories[i].Total > group.Categories[j].Total
		})
		report.Total += group.Total
	}
	sort.Slice(report.Groups, func(i, j int) bool {
		return report.Groups[i].Total > report.Groups[j].Total
	})
	return report
}

// assembleIncomeExpenseReport builds the month-keyed matrices. Expense
// amounts are negated (spending stored as negative amounts becomes a
// positive expense; a net refund month shows as negative expense).
func assembleIncomeExpenseReport(months []string, incomeRows []model.IncomeRow, expenseRows []model.ExpenseRow) *model.IncomeExpenseReport {
	report := &model.IncomeExpenseReport{
		Months:  months,
		Income:  model.IncomeMatrix{Totals: map[string]float64{}},
		Expense: model.ExpenseMatrix{Totals: map[string]float64{}},
		Net:     map[string]float64{},
	}
	for _, m := range months {
		report.Income.Totals[m] = 0
		report.Expense.Totals[m] = 0
	}

	var payees grouped[model.PayeeMonthlyAmounts]
	for _, row := range incomeRows {
		payee := payees.get(row.PayeeID, func() model.PayeeMonthlyAmounts {
			return model.PayeeMonthlyAmounts{PayeeID: row.PayeeID, Name: row.PayeeName, Amounts: map[string]float64{}}
		})
		payee.Amounts[row.Month] += row.Amount
		report.Income.Totals[row.Month] += row.Amount
	}
	report.Income.Payees = payees.values()

	var groups grouped[model.ExpenseGroupMonthly]
	var categories grouped[model.CategoryMonthlyAmounts]
	categoryGroup := map[uuid.UUID]uuid.UUID{}
	for _, row := range expenseRows {
		amount := -row.Net
		group := groups.get(row.GroupID, func() model.ExpenseGroupMonthly {
			return model.ExpenseGroupMonthly{
				CategoryGroupID: row.GroupID,
				Name:            row.GroupName,
				Totals:          map[string]float64{},
				Categories:      []model.CategoryMonthlyAmounts{},
			}
		})
		category := categories.get(row.CategoryID, func() model.CategoryMonthlyAmounts {
			categoryGroup[row.CategoryID] = row.GroupID
			return model.CategoryMonthlyAmounts{CategoryID: row.CategoryID, Name: row.CategoryName, Amounts: map[string]float64{}}
		})
		category.Amounts[row.Month] += amount
		group.Totals[row.Month] += amount
		report.Expense.Totals[row.Month] += amount
	}
	for _, category := range categories.values() {
		group := groups.byID[categoryGroup[category.CategoryID]]
		group.Categories = append(group.Categories, category)
	}
	report.Expense.Groups = groups.values()

	for _, m := range months {
		report.Net[m] = report.Income.Totals[m] - report.Expense.Totals[m]
	}
	return report
}

// assembleCashFlowReport reuses the income-expense matrices for earned
// income and spending, sets opening balances apart from income, and folds
// transfer rows into one AccountFlow per off-budget account. Accounts are
// sorted by total money moved, largest first.
func assembleCashFlowReport(
	months []string,
	incomeRows []model.IncomeRow,
	spendingRows []model.ExpenseRow,
	transferRows []model.TransferFlowRow,
) *model.CashFlowReport {
	earned := []model.IncomeRow{}
	opening := map[string]float64{}
	for _, m := range months {
		opening[m] = 0
	}
	for _, row := range incomeRows {
		switch {
		case row.Transfer:
		case row.Opening:
			opening[row.Month] += row.Amount
		default:
			earned = append(earned, row)
		}
	}
	matrices := assembleIncomeExpenseReport(months, earned, spendingRows)
	sort.SliceStable(matrices.Income.Payees, func(i, j int) bool {
		return sumAmounts(matrices.Income.Payees[i].Amounts) > sumAmounts(matrices.Income.Payees[j].Amounts)
	})

	var flows grouped[model.AccountFlow]
	for _, row := range transferRows {
		flow := flows.get(row.AccountID, func() model.AccountFlow {
			kind := "asset"
			if row.AccountType != "asset" {
				kind = "debt"
			}
			return model.AccountFlow{
				AccountID: row.AccountID,
				Name:      row.AccountName,
				Type:      row.AccountType,
				Kind:      kind,
				Closed:    row.Closed,
				In:        map[string]float64{},
				Out:       map[string]float64{},
			}
		})
		flow.In[row.Month] += row.In
		flow.Out[row.Month] += row.Out
		flow.RecategorizedCount += row.RecategorizedCount
		flow.RecategorizedAmount += row.RecategorizedAmount
	}
	transfers := flows.values()
	sort.SliceStable(transfers, func(i, j int) bool {
		return sumAmounts(transfers[i].In)+sumAmounts(transfers[i].Out) >
			sumAmounts(transfers[j].In)+sumAmounts(transfers[j].Out)
	})

	return &model.CashFlowReport{
		Months:          months,
		Income:          matrices.Income,
		Spending:        matrices.Expense,
		Transfers:       transfers,
		OpeningBalances: opening,
	}
}

func sumAmounts(amounts map[string]float64) float64 {
	total := 0.0
	for _, v := range amounts {
		total += v
	}
	return total
}
