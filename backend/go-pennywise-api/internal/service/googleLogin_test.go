package service

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestLogins_GetCurrentUser(t *testing.T) {
	ctx, userID := context.Background(), uuid.New()
	google := []model.AuthProviderUserResponse{{ProviderType: model.GoogleAuthProviderType, ProviderID: "gid"}}
	alice := &model.GoogleProviderUser{Name: "Alice", Email: "alice@example.com", Picture: "https://picture.url"}

	for _, tt := range []struct {
		name      string
		providers []model.AuthProviderUserResponse
		userErr   error
		profile   *model.UserWithCredentials // what Google's table has; nil: not asked
		lookupErr error
		want      model.GoogleProviderUser
	}{
		{name: "repo_error_propagates", userErr: assert.AnError},
		{name: "no_providers_returns_user"},
		{name: "missing_google_profile_is_skipped", providers: google, profile: &model.UserWithCredentials{}},
		{
			name:      "google_profile_fills_the_user",
			providers: google,
			profile:   &model.UserWithCredentials{GoogleProvider: alice},
			want:      *alice,
		},
		{name: "google_lookup_error_propagates", providers: google, lookupErr: assert.AnError},
		{
			name:      "unknown_provider_is_skipped",
			providers: []model.AuthProviderUserResponse{{ProviderType: "unknown", ProviderID: "xyz"}},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			authRepo, googleRepo := &mockAuthRepo{}, &mockGoogleProviderRepo{}
			user := &model.CurrentAuthUserResponse{ID: userID, Providers: tt.providers}
			authRepo.On("GetUserWithProviders", mock.Anything, userID).Return(user, tt.userErr)
			if tt.profile != nil || tt.lookupErr != nil {
				googleRepo.On("GetUserByGoogleIDAndClientType", mock.Anything, "gid", model.GoogleOAuthClientTypeWeb).
					Return(tt.profile, tt.lookupErr)
			}
			got, err := NewLogins(authTestConfig(), authRepo, googleRepo, newAuthSvcForTest(authRepo), nil).
				GetCurrentUser(ctx, userID)
			authRepo.AssertExpectations(t)
			googleRepo.AssertExpectations(t)
			if tt.userErr != nil || tt.lookupErr != nil {
				assert.Error(t, err)
				assert.Nil(t, got)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, userID, got.ID)
			assert.Equal(t, tt.want, model.GoogleProviderUser{Name: got.Name, Email: got.Email, Picture: got.Picture})
		})
	}
}
