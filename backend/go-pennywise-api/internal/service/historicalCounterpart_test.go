package service

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

func TestHistoricalCounterpartAlreadyRecorded(t *testing.T) {
	for _, statement := range []bool{true, false} {
		repo := new(mockTransactionRepo)
		svc := newTestTransactions(TransactionDeps{Transactions: repo})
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
		_, err := svc.Writer.transfers.create(ctx, b, uuid.New(), model.Transaction{Date: "2026-12-12", Amount: -68.39}, account, model.Payee{TransferAccountID: &target})
		require.ErrorContains(t, err, "Possible existing transfer")
		repo.AssertExpectations(t)
	}
}

// An entry already linked to another transfer isn't this one's other half.
func TestRepeatTransferNextToALinkedOne(t *testing.T) {
	repo := new(mockTransactionRepo)
	svc := newTestTransactions(TransactionDeps{Transactions: repo})
	b, target, linkedTo, created := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	ctx := WithAuditSource(context.Background(), "STATEMENT")
	from, to := "2026-12-09", "2026-12-15"
	filter := &model.TransactionFilter{AccountIDs: []uuid.UUID{target}, StartDate: &from, EndDate: &to}
	linked := model.Transaction{ID: uuid.New(), Amount: 5000, Date: "2026-12-10", Status: model.TransactionStatusApproved, TransferTransactionID: &linkedTo}
	unlinked := model.Transaction{ID: uuid.New(), Amount: 5000, Date: "2026-12-11", Status: model.TransactionStatusApproved}
	txn := model.Transaction{Date: "2026-12-12", Amount: -5000}
	payee := model.Payee{TransferAccountID: &target}

	repo.On("GetAll", ctx, b, filter).Return([]model.Transaction{linked}, nil).Once()
	repo.On("Create", ctx, mock.MatchedBy(func(c model.Transaction) bool {
		return c.Amount == 5000 && *c.AccountID == target
	})).Return([]model.Transaction{{ID: created}}, nil).Once()
	id, err := svc.Writer.transfers.create(ctx, b, uuid.New(), txn, model.Account{}, payee)
	require.NoError(t, err)
	require.Equal(t, created, id)

	repo.On("GetAll", ctx, b, filter).Return([]model.Transaction{linked, unlinked}, nil).Once()
	_, err = svc.Writer.transfers.create(ctx, b, uuid.New(), txn, model.Account{}, payee)
	require.ErrorContains(t, err, "Possible existing transfer on 2026-12-11")
	repo.AssertExpectations(t)
}
