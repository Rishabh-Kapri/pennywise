package service

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type removalAuth struct {
	AuthService
	provider string
}

func (a removalAuth) GetCurrentUser(_ context.Context, id uuid.UUID) (*model.CurrentAuthUserResponse, error) {
	return &model.CurrentAuthUserResponse{
		ID: id, Email: "member@example.test",
		Providers: []model.AuthProviderUserResponse{{ProviderID: a.provider}},
	}, nil
}

type removalSpy struct {
	repository.UserRemovalRepository
	removed uuid.UUID
}

func (r *removalSpy) RemoveUser(_ context.Context, id uuid.UUID, _ string, _ bool) error {
	r.removed = id
	return nil
}

func TestRemoveUserRequiresConfirmationAndRejectsDemo(t *testing.T) {
	id := uuid.New()
	spy := &removalSpy{}
	s := UserRemoval{Repo: spy, Auth: removalAuth{provider: demoGoogleID}}
	require.ErrorIs(t, s.Remove(t.Context(), id, "member@example.test"), ErrCannotRemoveUser)
	s.Auth = removalAuth{provider: "real"}
	for _, email := range []string{"", "other@example.test"} {
		require.ErrorIs(t, s.Remove(t.Context(), id, email), ErrCannotRemoveUser)
	}
	require.Equal(t, uuid.Nil, spy.removed)
	require.NoError(t, s.Remove(t.Context(), id, " Member@example.test "))
	require.Equal(t, id, spy.removed)
}
