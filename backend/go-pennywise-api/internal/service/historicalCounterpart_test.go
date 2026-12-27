package service

import (
	"context"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"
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

// Moving the same amount twice in three days is two transfers.
func TestCounterpartBesideAnotherTransfer(t *testing.T) {
	repo := new(mockTransactionRepo)
	svc := transactionService{repo: repo}
	b, target, half, made := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	ctx := WithAuditSource(context.Background(), "STATEMENT")
	repo.On("GetAll", ctx, b, mock.Anything).Return([]model.Transaction{
		{ID: uuid.New(), Amount: 10000, Date: "2026-12-01", TransferTransactionID: &half, Status: model.TransactionStatusApproved},
	}, nil)
	repo.On("Create", ctx, mock.Anything).Return([]model.Transaction{{ID: made}}, nil)
	id, err := svc.createCounterpartTxn(ctx, b, uuid.New(), model.Transaction{Date: "2026-12-03", Amount: -10000}, model.Account{}, model.Payee{TransferAccountID: &target})
	require.NoError(t, err)
	require.Equal(t, made, id)
}
