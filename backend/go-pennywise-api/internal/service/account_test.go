package service

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

func TestAccountService(t *testing.T) {
	budgetID := uuid.New()
	ctx := budgetCtxWith(budgetID)
	runRepoCalls(t, ctx, []repoCall[*mockAccountRepo]{
		{
			method: "GetAll",
			args:   []any{budgetID},
			answer: []model.Account{{ID: uuid.New()}},
			call: func(ctx context.Context, repo *mockAccountRepo) (any, error) {
				return NewAccountService(repo, &mockPayeeRepo{}, fakeDBTxn{}).GetAll(ctx)
			},
		},
		{
			method: "Search",
			args:   []any{budgetID, "savings"},
			answer: []model.Account{{Name: "Savings"}},
			call: func(ctx context.Context, repo *mockAccountRepo) (any, error) {
				return NewAccountService(repo, &mockPayeeRepo{}, fakeDBTxn{}).Search(ctx, "savings")
			},
		},
	})
}

// Validation runs before the transaction opens, so these need no database.
func TestAccountService_Validation(t *testing.T) {
	budgetID := uuid.New()
	ctx := budgetCtxWith(budgetID)
	taken := &mockAccountRepo{}
	taken.On("GetBySuffix", mock.Anything, budgetID, "1234").Return(&model.Account{ID: uuid.New()}, nil)

	for _, tt := range []struct {
		name    string
		repo    *mockAccountRepo
		account model.Account
		update  bool
		want    string
	}{
		{
			name:    "create_rejects_blank_name",
			account: model.Account{Name: "  ", Type: "checking"},
			want:    "name is required",
		},
		{
			name:    "create_rejects_unknown_type",
			account: model.Account{Name: "X", Type: "nope"},
			want:    "invalid account type",
		},
		{
			name:    "create_rejects_non_digit_suffix",
			account: model.Account{Name: "X", Type: "checking", Suffix: "12ab"},
			want:    "2-6 digits",
		},
		{
			name:    "create_rejects_suffix_used_by_another_account",
			repo:    taken,
			account: model.Account{Name: "X", Type: "creditCard", Suffix: "1234"},
			want:    "already uses suffix",
		},
		{name: "update_rejects_blank_name", update: true, want: "name is required"},
		{
			name:    "update_rejects_suffix_used_by_another_account",
			repo:    taken,
			account: model.Account{Name: "X", Suffix: "1234"},
			update:  true,
			want:    "already uses suffix",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			svc := NewAccountService(tt.repo, &mockPayeeRepo{}, fakeDBTxn{})
			var err error
			if tt.update {
				_, err = svc.Update(ctx, uuid.New(), tt.account)
			} else {
				_, err = svc.Create(ctx, tt.account)
			}
			assert.ErrorContains(t, err, tt.want)
		})
	}
}
