package service

import (
	"context"
	"testing"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

func TestCreateCounterpartTxn(t *testing.T) {
	budgetID, parentID, accountID := uuid.New(), uuid.New(), uuid.New()
	transferAccountID, transferPayeeID, transferTxnID := uuid.New(), uuid.New(), uuid.New()
	txn := model.Transaction{AccountID: &accountID, Amount: -42.50, Date: "2025-01-15"}
	mirrored := mock.MatchedBy(func(created model.Transaction) bool {
		return created.AccountID != nil && *created.AccountID == transferAccountID &&
			created.PayeeID != nil && *created.PayeeID == transferPayeeID &&
			created.TransferTransactionID != nil && *created.TransferTransactionID == parentID &&
			created.Amount == 42.50
	})

	for _, tt := range []struct {
		name    string
		rows    []model.Transaction
		repoErr error
		want    uuid.UUID
		code    errs.Code
	}{
		{name: "wraps transfer create failures", repoErr: assert.AnError, code: errs.CodeTransferCreateFailed},
		{
			name: "returns transfer not created when repo returns no rows",
			rows: []model.Transaction{},
			code: errs.CodeTransferNotCreated,
		},
		{
			name: "creates counterpart with correct fields",
			rows: []model.Transaction{{ID: transferTxnID}},
			want: transferTxnID,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repo := &mockTransactionRepo{}
			repo.On("Create", mock.Anything, mirrored).Return(tt.rows, tt.repoErr).Once()

			got, err := newTestTransactions(TransactionDeps{Transactions: repo}).Writer.transfers.create(
				context.Background(), budgetID, parentID, txn,
				model.Account{TransferPayeeID: &transferPayeeID}, model.Payee{TransferAccountID: &transferAccountID},
			)

			assert.Equal(t, tt.want, got)
			if tt.code == "" {
				assert.NoError(t, err)
			} else {
				assert.Equal(t, tt.code, appCode(t, err))
			}
			repo.AssertExpectations(t)
		})
	}
}

func TestReconcileTransfer(t *testing.T) {
	ctx := context.Background()

	budgetId := uuid.New()
	txnId := uuid.New()
	oldTransferTxnId := uuid.New()
	newTransferTxnId := uuid.New()
	oldPayeeId := uuid.New()
	newPayeeId := uuid.New()
	transferAccountId := uuid.New()

	tests := []struct {
		name          string
		wasTransfer   bool
		isTransfer    bool
		samePayee     bool
		setupMocks    func(*mockTransactionRepo)
		expectedError bool
	}{
		{
			name:        "wasTransfer_notTransfer_success",
			wasTransfer: true,
			isTransfer:  false,
			setupMocks: func(repo *mockTransactionRepo) {
				repo.On("DeleteById", ctx, budgetId, oldTransferTxnId).Return(nil).Once()
			},
			expectedError: false,
		},
		{
			name:        "wasTransfer_notTransfer_delete_error",
			wasTransfer: true,
			isTransfer:  false,
			setupMocks: func(repo *mockTransactionRepo) {
				repo.On("DeleteById", ctx, budgetId, oldTransferTxnId).Return(assert.AnError).Once()
			},
			expectedError: true,
		},
		{
			name:        "notTransfer_isTransfer_success",
			wasTransfer: false,
			isTransfer:  true,
			setupMocks: func(repo *mockTransactionRepo) {
				// Mock Create for counterpart
				repo.On("Create", ctx, mock.Anything).
					Return([]model.Transaction{{ID: newTransferTxnId}}, nil).
					Once()
			},
			expectedError: false,
		},
		{
			name:        "notTransfer_isTransfer_create_error",
			wasTransfer: false,
			isTransfer:  true,
			setupMocks: func(repo *mockTransactionRepo) {
				// Mock Create for counterpart
				repo.On("Create", ctx, mock.Anything).Return(nil, assert.AnError).Once()
			},
			expectedError: true,
		},
		{
			name:        "wasTransfer_isTransfer_differentPayee_success",
			wasTransfer: true,
			isTransfer:  true,
			samePayee:   false,
			setupMocks: func(repo *mockTransactionRepo) {
				repo.On("DeleteById", ctx, budgetId, oldTransferTxnId).Return(nil).Once()
				repo.On("Create", ctx, mock.Anything).
					Return([]model.Transaction{{ID: newTransferTxnId}}, nil).
					Once()
			},
			expectedError: false,
		},
		{
			name:        "wasTransfer_isTransfer_differentPayee_delete_error",
			wasTransfer: true,
			isTransfer:  true,
			samePayee:   false,
			setupMocks: func(repo *mockTransactionRepo) {
				repo.On("DeleteById", ctx, budgetId, oldTransferTxnId).Return(assert.AnError).Once()
			},
			expectedError: true,
		},
		{
			name:        "wasTransfer_isTransfer_differentPayee_create_error",
			wasTransfer: true,
			isTransfer:  true,
			samePayee:   false,
			setupMocks: func(repo *mockTransactionRepo) {
				repo.On("DeleteById", ctx, budgetId, oldTransferTxnId).Return(nil).Once()
				repo.On("Create", ctx, mock.Anything).Return(nil, assert.AnError).Once()
			},
			expectedError: true,
		},
		{
			name:        "wasTransfer_isTransfer_samePayee_success",
			wasTransfer: true,
			isTransfer:  true,
			samePayee:   true,
			setupMocks: func(repo *mockTransactionRepo) {
				repo.On("GetById", ctx, budgetId, oldTransferTxnId).
					Return(&model.Transaction{ID: oldTransferTxnId}, nil).Once()
				repo.On("Update", ctx, budgetId, oldTransferTxnId, mock.Anything).Return(nil).Once()
			},
			expectedError: false,
		},
		{
			name:        "wasTransfer_isTransfer_samePayee_update_error",
			wasTransfer: true,
			isTransfer:  true,
			samePayee:   true,
			setupMocks: func(repo *mockTransactionRepo) {
				repo.On("GetById", ctx, budgetId, oldTransferTxnId).
					Return(&model.Transaction{ID: oldTransferTxnId}, nil).Once()
				repo.On("Update", ctx, budgetId, oldTransferTxnId, mock.Anything).Return(assert.AnError).Once()
			},
			expectedError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockRepo := &mockTransactionRepo{}
			service := newTestTransactions(TransactionDeps{Transactions: mockRepo})

			tt.setupMocks(mockRepo)

			var oldTxn model.Transaction
			var newTxn model.Transaction
			var account model.Account
			var payee model.Payee

			oldTxn.ID = txnId
			if tt.wasTransfer {
				oldTxn.TransferTransactionID = &oldTransferTxnId
				oldTxn.TransferAccountID = &transferAccountId
			}
			if tt.samePayee {
				oldTxn.PayeeID = &oldPayeeId
				newTxn.PayeeID = &oldPayeeId
			} else {
				oldTxn.PayeeID = &oldPayeeId
				newTxn.PayeeID = &newPayeeId
			}

			if tt.isTransfer {
				payee.TransferAccountID = &transferAccountId
			}

			newTxn.Amount = 100 // for counterpart amount
			newTxn.Date = "2023-11-11"

			err := service.Writer.transfers.reconcile(ctx, budgetId, oldTxn, &newTxn, account, payee)

			if tt.expectedError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				if tt.wasTransfer && !tt.isTransfer {
					assert.Nil(t, newTxn.TransferAccountID)
					assert.Nil(t, newTxn.TransferTransactionID)
				}
				if tt.isTransfer {
					assert.Equal(t, transferAccountId, *newTxn.TransferAccountID)
				}
			}

			mockRepo.AssertExpectations(t)
		})
	}
}
