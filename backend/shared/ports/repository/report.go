package repository

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

type ReportRepository interface {
	GetIncomeRows(ctx context.Context, q model.ReportParams) ([]model.IncomeRow, error)
	GetExpenseRows(ctx context.Context, q model.ReportParams) ([]model.ExpenseRow, error)
	GetNetWorthByMonth(ctx context.Context, q model.ReportParams) ([]model.NetWorthPoint, error)
	GetCashFlowSpendingRows(ctx context.Context, q model.ReportParams) ([]model.ExpenseRow, error)
	GetTransferFlowRows(ctx context.Context, q model.ReportParams) ([]model.TransferFlowRow, error)
	GetLoanBalanceInputs(ctx context.Context, q model.ReportParams) ([]model.LoanBalanceInput, error)
}
