package service

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// repoCall is a service method that hands the call to its repository and
// returns the answer as it is.
type repoCall[R any] struct {
	method string
	args   []any // after the context
	answer any   // nil: the method returns only an error
	call   func(ctx context.Context, repo R) (any, error)
}

// mockedRepo is a pointer to a struct that embeds mock.Mock.
type mockedRepo[S any] interface {
	*S
	On(method string, args ...any) *mock.Call
	AssertExpectations(t mock.TestingT) bool
}

// runRepoCalls checks that each call returns the repository's answer, and its error.
func runRepoCalls[S any, R mockedRepo[S]](t *testing.T, ctx context.Context, calls []repoCall[R]) {
	t.Helper()
	for _, tc := range calls {
		stub := func(repo R, err error) {
			call := repo.On(tc.method, append([]any{mock.Anything}, tc.args...)...)
			if tc.answer == nil {
				call.Return(err)
			} else if err != nil {
				call.Return(nil, err)
			} else {
				call.Return(tc.answer, nil)
			}
		}
		t.Run(tc.method, func(t *testing.T) {
			repo := R(new(S))
			stub(repo, nil)
			got, err := tc.call(ctx, repo)
			assert.NoError(t, err)
			assert.Equal(t, tc.answer, got)
			repo.AssertExpectations(t)
		})
		t.Run(tc.method+"_error", func(t *testing.T) {
			repo := R(new(S))
			stub(repo, assert.AnError)
			got, err := tc.call(ctx, repo)
			assert.ErrorIs(t, err, assert.AnError)
			assert.Zero(t, got)
			repo.AssertExpectations(t)
		})
	}
}

func budgetCtxWith(budgetID uuid.UUID) context.Context {
	return utils.WithBudgetID(context.Background(), budgetID)
}
