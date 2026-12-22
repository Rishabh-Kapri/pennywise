package service

import (
	"context"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestHistoricalCounterpartAlreadyRecorded(t *testing.T) {
	for _, statement := range []bool{true, false} {
		repo := new(mockTransactionRepo)
		svc := transactionService{repo: repo}
		b, target := uuid.New(), uuid.New()
		ctx := context.Background()
		start := "2026-12-21"
		account := model.Account{BudgetStartDate: &start}
		if statement {
			account.BudgetStartDate = nil
			ctx = WithAuditSource(ctx, "STATEMENT")
		}
		from, to := "2026-12-09", "2026-12-15"
		repo.On("GetAll", ctx, b, &model.TransactionFilter{AccountIDs: []uuid.UUID{target}, StartDate: &from, EndDate: &to}).Return([]model.Transaction{{ID: uuid.New(), Amount: 68.39, Date: "2026-12-12", Status: model.TransactionStatusApproved}}, nil).Once()
		_, err := svc.createCounterpartTxn(ctx, b, uuid.New(), model.Transaction{Date: "2026-12-12", Amount: -68.39}, account, model.Payee{TransferAccountID: &target})
		require.ErrorContains(t, err, "Possible existing transfer")
		repo.AssertExpectations(t)
	}
}
