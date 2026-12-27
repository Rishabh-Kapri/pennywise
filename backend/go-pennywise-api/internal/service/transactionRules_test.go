package service

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

func TestLoadDependencies(t *testing.T) {
	ctx := context.WithValue(context.Background(), txMarker{}, true)
	f := newTxnFixture()
	transferAccountID := uuid.New()
	transferPayee := &model.Payee{ID: f.payeeID, TransferAccountID: &transferAccountID}

	for _, tt := range []struct {
		name  string
		setup func(d *txnSvcDeps)
		fails bool
	}{
		{name: "success", setup: f.expectDependencies},
		{
			name:  "budget_error",
			fails: true,
			setup: func(d *txnSvcDeps) {
				d.budget.On("GetById", txCtx, f.budgetID).Return(nil, assert.AnError).Once()
			},
		},
		{
			name:  "account_error",
			fails: true,
			setup: func(d *txnSvcDeps) {
				d.budget.On("GetById", txCtx, f.budgetID).Return(f.budget, nil).Once()
				d.account.On("GetById", txCtx, f.budgetID, f.accountID).Return(nil, assert.AnError).Once()
			},
		},
		{
			name:  "payee_error",
			fails: true,
			setup: func(d *txnSvcDeps) {
				d.budget.On("GetById", txCtx, f.budgetID).Return(f.budget, nil).Once()
				d.account.On("GetById", txCtx, f.budgetID, f.accountID).Return(f.account, nil).Once()
				d.payee.On("GetById", txCtx, f.budgetID, f.payeeID).Return(nil, assert.AnError).Once()
			},
		},
		{
			name:  "transfer_account_error",
			fails: true,
			setup: func(d *txnSvcDeps) {
				d.budget.On("GetById", txCtx, f.budgetID).Return(f.budget, nil).Once()
				d.account.On("GetById", txCtx, f.budgetID, f.accountID).Return(f.account, nil).Once()
				d.payee.On("GetById", txCtx, f.budgetID, f.payeeID).Return(transferPayee, nil).Once()
				d.account.On("GetById", txCtx, f.budgetID, transferAccountID).Return(nil, assert.AnError).Once()
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			svc, d := newTxnSvc()
			tt.setup(d)
			p, err := svc.Writer.rules.loadDependencies(ctx, f.budgetID, f.txn())
			d.assertExpectations(t)
			if tt.fails {
				assert.Error(t, err)
				return
			}
			assert.NoError(t, err)
			assert.NotNil(t, p.budget)
			assert.NotNil(t, p.account)
			assert.NotNil(t, p.payee)
		})
	}
}

func TestValidateTransactionPayload(t *testing.T) {
	validAccountID := uuid.New()
	validPayeeID := uuid.New()
	budgetId := uuid.MustParse("00000000-0000-0000-0000-000000000001")

	tests := []struct {
		name    string
		txn     model.Transaction
		wantErr bool
	}{
		{
			name: "missing_account_id",
			txn: model.Transaction{
				AccountID: nil,
			},
			wantErr: true,
		},
		{
			name: "missing_payee_id",
			txn: model.Transaction{
				AccountID: &validAccountID,
				PayeeID:   nil,
			},
			wantErr: true,
		},
		{
			name: "another_budget",
			txn: model.Transaction{
				BudgetID:  uuid.New(),
				AccountID: &validAccountID,
				PayeeID:   &validPayeeID,
				Date:      "2025-01-15",
			},
			wantErr: true,
		},
		{
			name:    "missing_account_id_in_the_budget",
			txn:     model.Transaction{BudgetID: budgetId, PayeeID: &validPayeeID, Date: "2025-01-15"},
			wantErr: true,
		},
		{
			name:    "missing_payee_id_in_the_budget",
			txn:     model.Transaction{BudgetID: budgetId, AccountID: &validAccountID, Date: "2025-01-15"},
			wantErr: true,
		},
		{
			name: "invalid_date",
			txn: model.Transaction{
				AccountID: &validAccountID,
				PayeeID:   &validPayeeID,
				Date:      "invalid-date",
			},
			wantErr: true,
		},
		{
			name: "zero_amount",
			txn: model.Transaction{
				AccountID: &validAccountID,
				PayeeID:   &validPayeeID,
				Date:      "2023-10-10",
				Amount:    0,
			},
			wantErr: true,
		},
		{
			name: "negative_amount",
			txn: model.Transaction{
				AccountID: &validAccountID,
				PayeeID:   &validPayeeID,
				Date:      "2023-10-10",
				Amount:    -50.0,
			},
			wantErr: true,
		},
		{
			name: "valid_payload",
			txn: model.Transaction{
				BudgetID:  budgetId,
				AccountID: &validAccountID,
				PayeeID:   &validPayeeID,
				Date:      "2023-10-10",
				Amount:    50.0,
			},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateTransactionPayload(tt.txn, budgetId)
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestValidateCategory(t *testing.T) {
	transferAccountID := uuid.New()
	categoryID := uuid.New()
	inflowCategoryID := uuid.New()

	tests := []struct {
		name       string
		categoryID *uuid.UUID
		account    model.Account
		payee      model.Payee
		amount     float64
		wantErr    bool
	}{
		{
			name:       "not_a_transfer",
			categoryID: &categoryID,
			account:    model.Account{Type: "savings"},
			payee:      model.Payee{TransferAccountID: nil},
			amount:     -100,
			wantErr:    false,
		},
		{
			name:       "transfer_without_category",
			categoryID: nil,
			account:    model.Account{Type: "savings"},
			payee:      model.Payee{TransferAccountID: &transferAccountID},
			amount:     -100,
			wantErr:    false,
		},
		{
			name:       "transfer_with_category_savings",
			categoryID: &categoryID,
			account:    model.Account{Type: "savings"},
			payee:      model.Payee{TransferAccountID: &transferAccountID},
			amount:     -100,
			wantErr:    true,
		},
		{
			name:       "transfer_with_category_checking",
			categoryID: &categoryID,
			account:    model.Account{Type: "checking"},
			payee:      model.Payee{TransferAccountID: &transferAccountID},
			amount:     -100,
			wantErr:    true,
		},
		{
			name:       "transfer_with_category_creditCard",
			categoryID: &categoryID,
			account:    model.Account{Type: "creditCard"},
			payee:      model.Payee{TransferAccountID: &transferAccountID},
			amount:     -100,
			wantErr:    true,
		},
		{
			name:       "category_on_tracking_account",
			categoryID: &categoryID,
			account:    model.Account{Type: "loan"},
			payee:      model.Payee{TransferAccountID: &transferAccountID},
			amount:     -100,
			wantErr:    true, // money on a tracking account isn't budgeted
		},
		{
			name:       "no_category_on_tracking_account",
			categoryID: nil,
			account:    model.Account{Type: "loan"},
			payee:      model.Payee{},
			amount:     -100,
			wantErr:    false,
		},
		{
			name:       "negative_inflow_amount",
			categoryID: &inflowCategoryID,
			account:    model.Account{Type: "savings"},
			payee:      model.Payee{TransferAccountID: nil},
			amount:     -100,
			wantErr:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var transferAccount *model.Account
			if tt.payee.TransferAccountID != nil {
				transferAccount = &model.Account{Type: "checking"}
			}
			err := validateCategory(tt.categoryID, inflowCategoryID, tt.account, transferAccount, tt.amount)
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}
