package service

import (
	"context"
	"errors"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	utils "github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// ErrInvalidReportRange is returned when startMonth is after endMonth;
// handlers map it to a 400 response.
var ErrInvalidReportRange = errors.New("startMonth must not be after endMonth")

const defaultReportMonths = 6

type ReportService struct {
	repo repository.ReportRepository
}

func NewReportService(r repository.ReportRepository) *ReportService {
	return &ReportService{repo: r}
}

// resolveReport fills in a request's budget, the months it left out and their days.
func resolveReport(ctx context.Context, q model.ReportParams) (_ model.ReportParams, err error) {
	q.BudgetID = utils.MustBudgetID(ctx)
	q.StartMonth, q.EndMonth, err = normalizeMonthRange(q.StartMonth, q.EndMonth)
	if err == nil {
		q.Start, q.End = monthBounds(q.StartMonth, q.EndMonth)
	}
	return q, err
}

func (s *ReportService) GetSpending(ctx context.Context, params model.ReportParams) (*model.SpendingReport, error) {
	q, err := resolveReport(ctx, params)
	if err != nil {
		return nil, err
	}

	rows, err := s.repo.GetExpenseRows(ctx, q)
	if err != nil {
		return nil, err
	}

	report := assembleSpendingReport(rows)
	report.StartMonth, report.EndMonth = q.StartMonth, q.EndMonth
	return report, nil
}

func (s *ReportService) GetIncomeExpense(ctx context.Context, params model.ReportParams) (*model.IncomeExpenseReport, error) {
	q, err := resolveReport(ctx, params)
	if err != nil {
		return nil, err
	}

	incomeRows, err := s.repo.GetIncomeRows(ctx, q)
	if err != nil {
		return nil, err
	}
	expenseRows, err := s.repo.GetExpenseRows(ctx, q)
	if err != nil {
		return nil, err
	}

	report := assembleIncomeExpenseReport(monthRange(q.StartMonth, q.EndMonth), incomeRows, expenseRows)
	report.StartMonth, report.EndMonth = q.StartMonth, q.EndMonth
	return report, nil
}

func (s *ReportService) GetNetWorth(ctx context.Context, params model.ReportParams) (*model.NetWorthReport, error) {
	q, err := resolveReport(ctx, params)
	if err != nil {
		return nil, err
	}

	points, err := s.repo.GetNetWorthByMonth(ctx, q)
	if err != nil {
		return nil, err
	}
	if points == nil {
		points = []model.NetWorthPoint{}
	}

	loans, err := s.repo.GetLoanBalanceInputs(ctx, q)
	if err != nil {
		return nil, err
	}
	for _, loan := range loans {
		balances := amortizeLoan(loan, q.EndMonth)
		for i := range points {
			points[i].Loans -= balances[points[i].Month]
		}
	}
	for i := range points {
		points[i].Liabilities += points[i].Loans
		points[i].NetWorth = points[i].Assets + points[i].Liabilities
	}
	return &model.NetWorthReport{StartMonth: q.StartMonth, EndMonth: q.EndMonth, Months: points}, nil
}

func (s *ReportService) GetCashFlow(ctx context.Context, params model.ReportParams) (*model.CashFlowReport, error) {
	q, err := resolveReport(ctx, params)
	if err != nil {
		return nil, err
	}

	incomeRows, err := s.repo.GetIncomeRows(ctx, q)
	if err != nil {
		return nil, err
	}
	spendingRows, err := s.repo.GetCashFlowSpendingRows(ctx, q)
	if err != nil {
		return nil, err
	}
	transferRows, err := s.repo.GetTransferFlowRows(ctx, q)
	if err != nil {
		return nil, err
	}

	report := assembleCashFlowReport(monthRange(q.StartMonth, q.EndMonth), incomeRows, spendingRows, transferRows)
	report.StartMonth, report.EndMonth = q.StartMonth, q.EndMonth
	return report, nil
}

func (s *ReportService) GetLoanHistories(ctx context.Context, params model.ReportParams) ([]model.LoanHistory, error) {
	params.BudgetID, params.EndMonth = utils.MustBudgetID(ctx), time.Now().Format("2006-01")
	_, params.End = monthBounds(params.EndMonth, params.EndMonth)

	loans, err := s.repo.GetLoanBalanceInputs(ctx, params)
	if err != nil {
		return nil, err
	}
	histories := make([]model.LoanHistory, 0, len(loans))
	for _, loan := range loans {
		history := model.LoanHistory{AccountID: loan.AccountID, Balance: loan.OriginalBalance, Months: loanSchedule(loan, params.EndMonth)}
		for _, m := range history.Months {
			history.PrincipalPaid += m.Principal
			history.InterestPaid += m.Interest
			history.Balance = m.Balance
		}
		histories = append(histories, history)
	}
	return histories, nil
}
