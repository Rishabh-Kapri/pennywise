package handler

import (
	"context"
	"net/http"
	"testing"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

type mockAuthService struct{ mock.Mock }

func (m *mockAuthService) LoginWithGoogle(ctx context.Context, req model.GoogleLoginRequest) (*model.AuthUserResponse, string, string, error) {
	args := m.Called(ctx, req)
	if v := args.Get(0); v != nil {
		return v.(*model.AuthUserResponse), args.String(1), args.String(2), args.Error(3)
	}
	return nil, "", "", args.Error(3)
}

func (m *mockAuthService) Logout(ctx context.Context, refreshToken string) error {
	return m.Called(ctx, refreshToken).Error(0)
}

func (m *mockAuthService) LogoutAll(ctx context.Context, userID uuid.UUID) error {
	return m.Called(ctx, userID).Error(0)
}

func (m *mockAuthService) GetCurrentUser(ctx context.Context, userID uuid.UUID) (*model.CurrentAuthUserResponse, error) {
	return result[*model.CurrentAuthUserResponse](m.Called(ctx, userID))
}

func (m *mockAuthService) RefreshToken(ctx context.Context, refreshToken string) (*model.RefreshTokenResponse, error) {
	return result[*model.RefreshTokenResponse](m.Called(ctx, refreshToken))
}

func newAuthHandler(svc *mockAuthService) AuthHandler {
	return AuthHandler{Logins: svc, Sessions: svc}
}

func TestAuthHandler_LoginWithGoogle(t *testing.T) {
	runHandlerCases(t, newAuthHandler, AuthHandler.LoginWithGoogle, []handlerCase{
		{name: "invalid_json_returns_400", body: "not-json", want: http.StatusBadRequest},
		{
			name: "service_error_returns_401",
			call: calls("LoginWithGoogle", model.GoogleLoginRequest{Code: "bad-code"}).
				returning(nil, "", "", assert.AnError),
			body: model.GoogleLoginRequest{Code: "bad-code"},
			want: http.StatusUnauthorized,
		},
		{
			name: "success_returns_200",
			call: calls("LoginWithGoogle", model.GoogleLoginRequest{Code: "valid-code"}).
				returning(&model.AuthUserResponse{ID: uuid.New(), Email: "alice@example.com"}, "access", "refresh", nil),
			body: model.GoogleLoginRequest{Code: "valid-code"},
			want: http.StatusOK,
		},
	})
}

func TestAuthHandler_GetCurrentUser(t *testing.T) {
	userID := uuid.New()
	runHandlerCases(t, newAuthHandler, AuthHandler.GetCurrentUser, []handlerCase{
		{name: "no_user_returns_401", want: http.StatusUnauthorized},
		{
			name: "service_error_returns_404",
			call: calls("GetCurrentUser", userID).returning(nil, assert.AnError),
			as:   asUser(userID),
			want: http.StatusNotFound,
		},
		{
			name: "success_returns_200",
			call: calls("GetCurrentUser", userID).returning(&model.CurrentAuthUserResponse{}, nil),
			as:   asUser(userID),
			want: http.StatusOK,
		},
	})
}

func TestAuthHandler_RefreshToken(t *testing.T) {
	runHandlerCases(t, newAuthHandler, AuthHandler.RefreshToken, []handlerCase{
		{name: "invalid_json_returns_400", body: "not-json", want: http.StatusBadRequest},
		{
			name: "success_returns_200",
			call: calls("RefreshToken", "my-refresh-token").
				returning(&model.RefreshTokenResponse{AccessToken: "new-access-token", ExpiresIn: 900}, nil),
			body: model.RefreshTokenRequest{RefreshToken: "my-refresh-token"},
			want: http.StatusOK,
		},
		{
			name: "bad_token_returns_401",
			call: calls("RefreshToken", "my-refresh-token").
				returning(nil, errs.New(errs.CodeAuthInvalidCredentials, "invalid refresh token")),
			body: model.RefreshTokenRequest{RefreshToken: "my-refresh-token"},
			want: http.StatusUnauthorized,
		},
		{
			name: "outage_is_not_a_401",
			call: calls("RefreshToken", "my-refresh-token").
				returning(nil, errs.New(errs.CodeAuthLookupFailed, "database is down")),
			body: model.RefreshTokenRequest{RefreshToken: "my-refresh-token"},
			want: http.StatusServiceUnavailable,
		},
	})
}
