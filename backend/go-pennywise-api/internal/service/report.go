package service

import (
	"context"
	"errors"
	"math"
	"sort"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	utils "github.com/Rishabh-Kapri/pennywise/backend/shared/utils"

	"github.com/google/uuid"
)

// ErrInvalidReportRange is returned when startMonth is after endMonth;
// handlers map it to a 400 response.
var ErrInvalidReportRange = errors.New("startMonth must not be after endMonth")

const defaultReportMonths = 6

type ReportService interface {
	GetSpending(ctx context.Context, params model.ReportParams) (*model.SpendingReport, error)
	GetIncomeExpense(ctx context.Context, params model.ReportParams) (*model.IncomeExpenseReport, error)
	GetNetWorth(ctx context.Context, params model.ReportParams) (*model.NetWorthReport, error)
	GetCashFlow(ctx context.Context, params model.ReportParams) (*model.CashFlowReport, error)
	GetLoanHistories(ctx context.Context, params model.ReportParams) ([]model.LoanHistory, error)
}

type reportService struct {
	repo repository.ReportRepository
}

func NewReportService(r repository.ReportRepository) ReportService {
	return &reportService{repo: r}
}

func (s *reportService) GetSpending(ctx context.Context, params model.ReportParams) (*model.SpendingReport, error) {
	budgetId := utils.MustBudgetID(ctx)
	repo := s.repo.ForPerson(params.Person)
	startMonth, endMonth, err := normalizeMonthRange(params.StartMonth, params.EndMonth)
	if err != nil {
		return nil, err
	}
	startDate, endDateExcl := monthBounds(startMonth, endMonth)

	rows, err := repo.GetSpendingRows(ctx, budgetId, startDate, endDateExcl, params.AccountIDs, params.CategoryIDs, params.TagIDs)
	if err != nil {
		return nil, err
	}

	report := assembleSpendingReport(rows)
	report.StartMonth = startMonth
	report.EndMonth = endMonth
	return report, nil
}

func (s *reportService) GetIncomeExpense(ctx context.Context, params model.ReportParams) (*model.IncomeExpenseReport, error) {
	budgetId := utils.MustBudgetID(ctx)
	repo := s.repo.ForPerson(params.Person)
	startMonth, endMonth, err := normalizeMonthRange(params.StartMonth, params.EndMonth)
	if err != nil {
		return nil, err
	}
	startDate, endDateExcl := monthBounds(startMonth, endMonth)

	incomeRows, err := repo.GetIncomeRows(ctx, budgetId, startDate, endDateExcl, params.AccountIDs, params.TagIDs)
	if err != nil {
		return nil, err
	}
	expenseRows, err := repo.GetExpenseRows(ctx, budgetId, startDate, endDateExcl, params.AccountIDs, params.CategoryIDs, params.TagIDs)
	if err != nil {
		return nil, err
	}

	report := assembleIncomeExpenseReport(monthRange(startMonth, endMonth), incomeRows, expenseRows)
	report.StartMonth = startMonth
	report.EndMonth = endMonth
	return report, nil
}

func (s *reportService) GetNetWorth(ctx context.Context, params model.ReportParams) (*model.NetWorthReport, error) {
	budgetId := utils.MustBudgetID(ctx)
	repo := s.repo.ForPerson(params.Person)
	startMonth, endMonth, err := normalizeMonthRange(params.StartMonth, params.EndMonth)
	if err != nil {
		return nil, err
	}
	startDate, endDateExcl := monthBounds(startMonth, endMonth)

	points, err := repo.GetNetWorthByMonth(ctx, budgetId, startMonth+"-01", endMonth+"-01", startDate, endDateExcl, params.AccountIDs)
	if err != nil {
		return nil, err
	}
	if points == nil {
		points = []model.NetWorthPoint{}
	}

	loans, err := repo.GetLoanBalanceInputs(ctx, budgetId, endDateExcl, params.AccountIDs)
	if err != nil {
		return nil, err
	}
	for _, loan := range loans {
		balances := amortizeLoan(loan, endMonth)
		for i := range points {
			points[i].Loans -= balances[points[i].Month]
		}
	}
	for i := range points {
		points[i].Liabilities += points[i].Loans
		points[i].NetWorth = points[i].Assets + points[i].Liabilities
	}
	return &model.NetWorthReport{StartMonth: startMonth, EndMonth: endMonth, Months: points}, nil
}

func (s *reportService) GetCashFlow(ctx context.Context, params model.ReportParams) (*model.CashFlowReport, error) {
	budgetId := utils.MustBudgetID(ctx)
	repo := s.repo.ForPerson(params.Person)
	startMonth, endMonth, err := normalizeMonthRange(params.StartMonth, params.EndMonth)
	if err != nil {
		return nil, err
	}
	startDate, endDateExcl := monthBounds(startMonth, endMonth)

	incomeRows, err := repo.GetCashFlowIncomeRows(ctx, budgetId, startDate, endDateExcl, params.AccountIDs, params.TagIDs)
	if err != nil {
		return nil, err
	}
	spendingRows, err := repo.GetCashFlowSpendingRows(ctx, budgetId, startDate, endDateExcl, params.AccountIDs, params.CategoryIDs, params.TagIDs)
	if err != nil {
		return nil, err
	}
	transferRows, err := repo.GetTransferFlowRows(ctx, budgetId, startDate, endDateExcl, params.AccountIDs, params.TagIDs)
	if err != nil {
		return nil, err
	}

	report := assembleCashFlowReport(monthRange(startMonth, endMonth), incomeRows, spendingRows, transferRows)
	report.StartMonth = startMonth
	report.EndMonth = endMonth
	return report, nil
}

func (s *reportService) GetLoanHistories(ctx context.Context, params model.ReportParams) ([]model.LoanHistory, error) {
	budgetId := utils.MustBudgetID(ctx)
	repo := s.repo.ForPerson(params.Person)
	endMonth := time.Now().Format("2006-01")
	_, endDateExcl := monthBounds(endMonth, endMonth)

	loans, err := repo.GetLoanBalanceInputs(ctx, budgetId, endDateExcl, params.AccountIDs)
	if err != nil {
		return nil, err
	}
	histories := make([]model.LoanHistory, 0, len(loans))
	for _, loan := range loans {
		history := model.LoanHistory{AccountID: loan.AccountID, Balance: loan.OriginalBalance, Months: loanSchedule(loan, endMonth)}
		for _, m := range history.Months {
			history.PrincipalPaid += m.Principal
			history.InterestPaid += m.Interest
			history.Balance = m.Balance
		}
		histories = append(histories, history)
	}
	return histories, nil
}

// amortizeLoan returns the outstanding balance (positive) at the end of each
// month from the loan's start month to endMonth; see loanSchedule.
func amortizeLoan(loan model.LoanBalanceInput, endMonth string) map[string]float64 {
	balances := map[string]float64{}
	for _, m := range loanSchedule(loan, endMonth) {
		balances[m.Month] = m.Balance
	}
	return balances
}

// loanSchedule walks a loan month by month from its start month to endMonth.
// Each payment first clears the interest accrued so far, the rest reducing
// principal; Balance is the principal left after the month's payment, which is
// what a loan statement shows. Interest uses the rate in effect on each day.
//
// With a first EMI date, interest runs from due date to due date the way
// lenders charge it: a full period is a twelfth of the yearly rate, a broken one
// goes by days, and interest before the first full period is paid on its own.
// Without one, it accrues by calendar month after the month's payment.
//
// A marked prepayment reduces principal, and so interest, from the day it was made.
// Any other payment counts on the EMI date, so a late debit costs nothing extra.
//
// Months before the first recorded payment assume the EMI in effect was paid, so
// a loan that predates the app doesn't balloon. PaymentsFrom moves that point,
// adding anything recorded earlier to the assumed EMI. After it, a missing payment or
// one awaiting review is never assumed. An unparseable start yields no months.
func loanSchedule(loan model.LoanBalanceInput, endMonth string) []model.LoanMonth {
	months := []model.LoanMonth{}
	start, err := time.Parse("2006-01-02", loan.StartDate)
	if err != nil {
		if start, err = time.Parse("2006-01", loan.StartDate); err != nil {
			return months
		}
	}
	startMonth := start.Format("2006-01")
	startDay := start.Format(time.DateOnly)

	terms := []model.LoanTerm{{EffectiveOn: startDay, Amount: loan.MonthlyPayment, Rate: loan.InterestRate}}
	for _, term := range loan.Terms {
		if term.EffectiveOn > startDay {
			terms = append(terms, term)
		}
	}
	termOn := func(day string) model.LoanTerm {
		current := terms[0]
		for _, term := range terms[1:] {
			if term.EffectiveOn <= day {
				current = term
			}
		}
		return current
	}
	// interest on principal over [from, to), as a fraction of it
	interest := func(from, to time.Time, daysInYear float64) float64 {
		sum := 0.0
		for day := from; day.Before(to); day = day.AddDate(0, 0, 1) {
			sum += termOn(day.Format(time.DateOnly)).Rate / 100 / daysInYear
		}
		return sum
	}

	var firstDue time.Time
	anchored := false
	if loan.FirstPayment != nil {
		if first, err := time.Parse(time.DateOnly, *loan.FirstPayment); err == nil && !first.Before(start) {
			firstDue, anchored = first, true
		}
	}
	firstDueMonth := firstDue.Format("2006-01")

	firstPaid := ""
	for month := range loan.Payments {
		if month >= startMonth && (firstPaid == "" || month < firstPaid) {
			firstPaid = month
		}
	}

	if loan.PaymentsFrom != nil && len(*loan.PaymentsFrom) >= 7 {
		firstPaid = (*loan.PaymentsFrom)[:7]
	}

	principal := loan.OriginalBalance
	accrued := 0.0         // interest charged but not yet paid
	assumedInterest := 0.0 // of that, assumed paid before the first EMI
	prepaid := []prepaidPrincipal{}
	// charge adds interest over [from, to). A month's prepayments are already off
	// principal by then, so put each one back for the days before it was made.
	charge := func(from, to time.Time, daysInYear float64) {
		accrued += principal * interest(from, to, daysInYear)
		for _, p := range prepaid {
			until := p.day
			if until.After(to) {
				until = to
			}
			accrued += p.amount * interest(from, until, daysInYear)
		}
	}
	for m := startMonth; m <= endMonth; m = addMonthsToKey(m, 1) {
		month, _ := time.Parse("2006-01", m)
		next := month.AddDate(0, 1, 0)
		beforeEMI := anchored && m < firstDueMonth
		dueDay := next.AddDate(0, 0, -1).Format(time.DateOnly)

		extra, extraInterest, extraPrincipal := 0.0, 0.0, 0.0
		for _, p := range loan.Prepayments {
			day, err := time.Parse(time.DateOnly, p.Date)
			if err != nil || day.Format("2006-01") != m {
				continue
			}
			arrears := math.Min(p.Amount, accrued)
			reduces := math.Min(p.Amount-arrears, principal)
			accrued -= arrears
			principal -= reduces
			extra += p.Amount
			extraInterest += arrears
			extraPrincipal += reduces
			prepaid = append(prepaid, prepaidPrincipal{day, reduces})
		}
		if anchored {
			if beforeEMI {
				// Interest alone, charged on the same day of the month as the EMI will be.
				from, to := interestPeriod(loan, firstDue, m)
				if from.Before(start) {
					from = start
				}
				charge(from, to, 365)
			} else {
				due := monthlyDue(firstDue, m)
				dueDay = due.Format(time.DateOnly)
				from, to := interestPeriod(loan, firstDue, m)
				if from.Before(start) {
					charge(start, to, 365)
				} else {
					charge(from, to, to.Sub(from).Hours()/24*12)
				}
			}
		}

		// Money beyond the principal pays interest like any other payment.
		surplus := extra - extraInterest - extraPrincipal
		payment := loan.Payments[m] + surplus
		settled := loan.SettledOn != nil && m == (*loan.SettledOn)[:7]
		assumed := (firstPaid == "" || m < firstPaid) && (anchored || m != startMonth) && !(settled && dueDay > *loan.SettledOn)
		if assumed {
			scheduled := termOn(dueDay).Amount
			if beforeEMI {
				scheduled = accrued
			}
			payment = math.Min(scheduled+payment, principal+accrued)
		}

		if beforeEMI && assumed {
			assumedInterest += payment
		}
		if _, recorded := loan.Payments[m]; recorded && anchored && !assumed && m <= firstDueMonth {
			emi, slack := termOn(dueDay).Amount, interestSlack(principal, termOn(startDay).Rate)
			switch {
			case payment < emi && math.Abs(payment-accrued) <= slack:
				// The lender counted a day or two differently. None of it is principal.
				accrued = payment
			case m == firstDueMonth && assumedInterest > 0 && math.Abs(payment-emi-assumedInterest) <= slack:
				// The interest before the first EMI came with it, not in the months it was assumed.
				for i := range months {
					if months[i].Assumed {
						months[i].Payment -= months[i].Interest
						months[i].Interest = 0
					}
				}
				accrued += payment - emi
			}
		}
		toInterest := math.Max(math.Min(payment, accrued), 0)
		toPrincipal := math.Min(payment-toInterest, principal)
		accrued -= toInterest
		principal -= toPrincipal
		if settled {
			// The lender's word: whatever Pennywise still had is gone, not repaid.
			principal = 0
		}
		months = append(months, model.LoanMonth{
			Month:      m,
			Payment:    payment - surplus + extra,
			Interest:   toInterest + extraInterest,
			Principal:  toPrincipal + extraPrincipal,
			Balance:    principal,
			Assumed:    assumed,
			Prepayment: extra,
		})
		if settled {
			break
		}

		if !anchored {
			if m == startMonth {
				charge(start, next, 365)
			} else {
				charge(month, next, next.Sub(month).Hours()/24*12)
			}
		}
	}
	return months
}

// interestPeriod is the days the payment due in a month pays interest for: since
// the last EMI date, or the calendar month before.
func interestPeriod(loan model.LoanBalanceInput, firstDue time.Time, m string) (from, to time.Time) {
	if loan.InterestByMonth {
		to, _ = time.Parse("2006-01", m)
		return to.AddDate(0, -1, 0), to
	}
	return monthlyDue(firstDue, addMonthsToKey(m, -1)), monthlyDue(firstDue, m)
}

// interestSlack is how far a lender's interest before the first EMI may be from
// ours: three days of it. Lenders differ on which days count.
func interestSlack(principal, rate float64) float64 {
	return principal*rate/100/365*3 + 1
}

type prepaidPrincipal struct {
	day    time.Time
	amount float64
}

// monthlyDue is the EMI's due date in a month: the first EMI's day, or the last
// day of a shorter month.
func monthlyDue(first time.Time, month string) time.Time {
	m, _ := time.Parse("2006-01", month)
	last := m.AddDate(0, 1, -1)
	if first.Day() >= last.Day() {
		return last
	}
	return m.AddDate(0, 0, first.Day()-1)
}

// loanBalanceOn is the principal outstanding at the end of a day. loan must hold
// only the payments booked up to that day.
func loanBalanceOn(loan model.LoanBalanceInput, day time.Time) float64 {
	months := loanSchedule(loan, day.Format("2006-01"))
	if len(months) == 0 {
		return loan.OriginalBalance
	}
	last := months[len(months)-1]
	if loan.SettledOn != nil {
		return last.Balance
	}
	due := loan.StartDate
	if loan.FirstPayment != nil {
		due = *loan.FirstPayment
	}
	if first, err := time.Parse(time.DateOnly, due); err == nil && last.Assumed && monthlyDue(first, last.Month).After(day) {
		return math.Max(last.Balance+last.Principal-loan.Payments[last.Month]-last.Prepayment, 0)
	}
	return last.Balance
}

// normalizeMonthRange fills in defaults (endMonth = current month,
// startMonth = a defaultReportMonths window ending there) and rejects
// inverted ranges. Format validation happens in the handler.
func normalizeMonthRange(startMonth, endMonth string) (string, string, error) {
	if endMonth == "" {
		endMonth = time.Now().Format("2006-01")
	}
	if startMonth == "" {
		startMonth = addMonthsToKey(endMonth, -(defaultReportMonths - 1))
	}
	if startMonth > endMonth {
		return "", "", ErrInvalidReportRange
	}
	return startMonth, endMonth, nil
}

// monthBounds converts an inclusive month range into TEXT date bounds:
// startDate = first day of startMonth, endDateExcl = first day of the month
// after endMonth. Zero-padded ISO strings compare lexicographically.
func monthBounds(startMonth, endMonth string) (string, string) {
	return startMonth + "-01", addMonthsToKey(endMonth, 1) + "-01"
}

// addMonthsToKey shifts a "YYYY-MM" key by delta months (handles year
// rollover via time.AddDate).
func addMonthsToKey(monthKey string, delta int) string {
	t, err := time.Parse("2006-01", monthKey)
	if err != nil {
		return monthKey
	}
	return t.AddDate(0, delta, 0).Format("2006-01")
}

// monthRange returns every "YYYY-MM" key from start to end inclusive.
func monthRange(startMonth, endMonth string) []string {
	months := []string{}
	for m := startMonth; m <= endMonth; m = addMonthsToKey(m, 1) {
		months = append(months, m)
	}
	return months
}

// assembleSpendingReport groups flat rows per category group. Totals are
// ABS of the summed amounts (legacy reports behavior); zero rows are
// dropped and groups/categories sorted by total desc.
func assembleSpendingReport(rows []model.SpendingRow) *model.SpendingReport {
	groupsById := map[uuid.UUID]*model.SpendingGroupReport{}
	order := []uuid.UUID{}

	for _, row := range rows {
		total := math.Abs(row.Net)
		if total == 0 {
			continue
		}
		group, ok := groupsById[row.GroupID]
		if !ok {
			group = &model.SpendingGroupReport{CategoryGroupID: row.GroupID, Name: row.GroupName}
			groupsById[row.GroupID] = group
			order = append(order, row.GroupID)
		}
		group.Categories = append(group.Categories, model.SpendingCategoryReport{
			CategoryID: row.CategoryID,
			Name:       row.CategoryName,
			Total:      total,
		})
		group.Total += total
	}

	report := &model.SpendingReport{Groups: []model.SpendingGroupReport{}}
	for _, id := range order {
		group := groupsById[id]
		sort.Slice(group.Categories, func(i, j int) bool {
			return group.Categories[i].Total > group.Categories[j].Total
		})
		report.Total += group.Total
		report.Groups = append(report.Groups, *group)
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
		Income:  model.IncomeMatrix{Payees: []model.PayeeMonthlyAmounts{}, Totals: map[string]float64{}},
		Expense: model.ExpenseMatrix{Groups: []model.ExpenseGroupMonthly{}, Totals: map[string]float64{}},
		Net:     map[string]float64{},
	}
	for _, m := range months {
		report.Income.Totals[m] = 0
		report.Expense.Totals[m] = 0
	}

	payeesById := map[uuid.UUID]*model.PayeeMonthlyAmounts{}
	payeeOrder := []uuid.UUID{}
	for _, row := range incomeRows {
		payee, ok := payeesById[row.PayeeID]
		if !ok {
			payee = &model.PayeeMonthlyAmounts{PayeeID: row.PayeeID, Name: row.PayeeName, Amounts: map[string]float64{}}
			payeesById[row.PayeeID] = payee
			payeeOrder = append(payeeOrder, row.PayeeID)
		}
		payee.Amounts[row.Month] += row.Amount
		report.Income.Totals[row.Month] += row.Amount
	}
	for _, id := range payeeOrder {
		report.Income.Payees = append(report.Income.Payees, *payeesById[id])
	}

	groupsById := map[uuid.UUID]*model.ExpenseGroupMonthly{}
	groupOrder := []uuid.UUID{}
	categoriesById := map[uuid.UUID]*model.CategoryMonthlyAmounts{}
	categoryGroup := map[uuid.UUID]uuid.UUID{}
	categoryOrder := []uuid.UUID{}
	for _, row := range expenseRows {
		amount := -row.Net
		group, ok := groupsById[row.GroupID]
		if !ok {
			group = &model.ExpenseGroupMonthly{
				CategoryGroupID: row.GroupID,
				Name:            row.GroupName,
				Totals:          map[string]float64{},
				Categories:      []model.CategoryMonthlyAmounts{},
			}
			groupsById[row.GroupID] = group
			groupOrder = append(groupOrder, row.GroupID)
		}
		category, ok := categoriesById[row.CategoryID]
		if !ok {
			category = &model.CategoryMonthlyAmounts{CategoryID: row.CategoryID, Name: row.CategoryName, Amounts: map[string]float64{}}
			categoriesById[row.CategoryID] = category
			categoryGroup[row.CategoryID] = row.GroupID
			categoryOrder = append(categoryOrder, row.CategoryID)
		}
		category.Amounts[row.Month] += amount
		group.Totals[row.Month] += amount
		report.Expense.Totals[row.Month] += amount
	}
	for _, id := range categoryOrder {
		group := groupsById[categoryGroup[id]]
		group.Categories = append(group.Categories, *categoriesById[id])
	}
	for _, id := range groupOrder {
		report.Expense.Groups = append(report.Expense.Groups, *groupsById[id])
	}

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
	incomeRows []model.CashFlowIncomeRow,
	spendingRows []model.ExpenseRow,
	transferRows []model.TransferFlowRow,
) *model.CashFlowReport {
	earned := []model.IncomeRow{}
	opening := map[string]float64{}
	for _, m := range months {
		opening[m] = 0
	}
	for _, row := range incomeRows {
		if row.Opening {
			opening[row.Month] += row.Amount
			continue
		}
		earned = append(earned, model.IncomeRow{Month: row.Month, PayeeID: row.PayeeID, PayeeName: row.PayeeName, Amount: row.Amount})
	}
	matrices := assembleIncomeExpenseReport(months, earned, spendingRows)
	sort.SliceStable(matrices.Income.Payees, func(i, j int) bool {
		return sumAmounts(matrices.Income.Payees[i].Amounts) > sumAmounts(matrices.Income.Payees[j].Amounts)
	})

	flowsById := map[uuid.UUID]*model.AccountFlow{}
	order := []uuid.UUID{}
	for _, row := range transferRows {
		flow, ok := flowsById[row.AccountID]
		if !ok {
			kind := "asset"
			if row.AccountType != "asset" {
				kind = "debt"
			}
			flow = &model.AccountFlow{
				AccountID: row.AccountID,
				Name:      row.AccountName,
				Type:      row.AccountType,
				Kind:      kind,
				Closed:    row.Closed,
				In:        map[string]float64{},
				Out:       map[string]float64{},
			}
			flowsById[row.AccountID] = flow
			order = append(order, row.AccountID)
		}
		flow.In[row.Month] += row.In
		flow.Out[row.Month] += row.Out
		flow.RecategorizedCount += row.RecategorizedCount
		flow.RecategorizedAmount += row.RecategorizedAmount
	}
	transfers := make([]model.AccountFlow, 0, len(order))
	for _, id := range order {
		transfers = append(transfers, *flowsById[id])
	}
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
