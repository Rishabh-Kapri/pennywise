package service

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/config"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

// newAuthSvcForTest builds the sessions service with a
// predictable JWT secret so we can generate and validate tokens in tests.
func newAuthSvcForTest(repo *mockAuthRepo) *AuthSessions {
	return NewAuthSessions(authTestConfig().JWTSecret, repo, nil)
}

func authTestConfig() config.Config {
	return config.Config{JWTSecret: "test-jwt-secret"}
}

func TestAuthService_GenerateAccessToken(t *testing.T) {
	userID := uuid.New()
	svc := newAuthSvcForTest(&mockAuthRepo{})

	t.Run("generates_valid_token", func(t *testing.T) {
		tok, err := svc.GenerateAccessToken(context.Background(), userID, 1)
		assert.NoError(t, err)
		assert.NotEmpty(t, tok)
	})
	t.Run("token_has_correct_subject", func(t *testing.T) {
		tok, err := svc.GenerateAccessToken(context.Background(), userID, 2)
		assert.NoError(t, err)
		parsed, err := jwt.Parse(tok, func(t *jwt.Token) (any, error) {
			return []byte("test-jwt-secret"), nil
		}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}))
		assert.NoError(t, err)
		sub, _ := parsed.Claims.GetSubject()
		assert.Equal(t, userID.String(), sub)
	})
}

func TestAuthService_IssueTokens(t *testing.T) {
	userID := uuid.New()
	repo := &mockAuthRepo{}
	svc := newAuthSvcForTest(repo)

	access, refresh, err := svc.IssueTokens(context.Background(), &model.AuthUser{ID: userID, TokenVersion: 3})
	require.NoError(t, err)

	claims := parseTestClaims(t, access)
	assert.Equal(t, "access", claims["typ"])
	assert.EqualValues(t, 3, claims["version"])

	claims = parseTestClaims(t, refresh)
	assert.Equal(t, "refresh", claims["typ"])
	sessionID := uuid.MustParse(claims["jti"].(string))
	session, err := repo.GetRefreshSession(context.Background(), sessionID)
	require.NoError(t, err)
	assert.Equal(t, userID, session.UserID)
	assert.Equal(t, hashRefreshToken(refresh), session.TokenHash, "only a hash is stored")
	assert.NotEqual(t, refresh, session.TokenHash)
}

func parseTestClaims(t *testing.T, tok string) jwt.MapClaims {
	t.Helper()
	parsed, err := jwt.Parse(tok, func(t *jwt.Token) (any, error) {
		return []byte("test-jwt-secret"), nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}))
	require.NoError(t, err)
	return parsed.Claims.(jwt.MapClaims)
}

func TestAuthService_ValidateToken(t *testing.T) {
	userID := uuid.New()
	svc := newAuthSvcForTest(&mockAuthRepo{})

	t.Run("valid_token_returns_token", func(t *testing.T) {
		tok, _ := svc.GenerateAccessToken(context.Background(), userID, 1)
		result, err := svc.ValidateToken(context.Background(), tok)
		assert.NoError(t, err)
		assert.NotNil(t, result)
		assert.True(t, result.Valid)
	})
	t.Run("invalid_token_returns_error", func(t *testing.T) {
		result, err := svc.ValidateToken(context.Background(), "not.a.token")
		assert.Error(t, err)
		assert.Nil(t, result)
	})
	t.Run("expired_token_returns_error", func(t *testing.T) {
		// Build a token that expired in the past
		t2 := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
			"sub": userID.String(),
			"exp": time.Now().Add(-time.Hour).Unix(),
			"iss": "pennywise",
			"iat": time.Now().Add(-2 * time.Hour).Unix(),
		})
		expiredTok, _ := t2.SignedString([]byte("test-jwt-secret"))
		result, err := svc.ValidateToken(context.Background(), expiredTok)
		assert.Error(t, err)
		assert.Nil(t, result)
	})
}

func TestRefreshLosesRaceToLogout(t *testing.T) {
	ctx := context.Background()
	repo := &mockAuthRepo{}
	svc := newAuthSvcForTest(repo)
	user := &model.AuthUser{ID: uuid.New(), TokenVersion: 1}
	_, refresh, err := svc.IssueTokens(ctx, user)
	require.NoError(t, err)
	id := uuid.MustParse(parseTestClaims(t, refresh)["jti"].(string))
	repo.On("FindByID", mock.Anything, user.ID).Run(func(mock.Arguments) { require.NoError(t, repo.RevokeRefreshSession(ctx, id)) }).Return(user, nil).Once()
	res, err := svc.RefreshToken(ctx, refresh)
	require.Error(t, err)
	require.Nil(t, res)
	repo.AssertExpectations(t)
}

func TestAuthService_RefreshToken(t *testing.T) {
	ctx := context.Background()
	userID := uuid.New()
	user := &model.AuthUser{ID: userID, TokenVersion: 1}
	setup := func(t *testing.T) (*AuthSessions, *mockAuthRepo, string) {
		repo := &mockAuthRepo{}
		repo.On("FindByID", mock.Anything, userID).Return(user, nil).Maybe()
		svc := newAuthSvcForTest(repo)
		_, refresh, err := svc.IssueTokens(ctx, user)
		require.NoError(t, err)
		return svc, repo, refresh
	}
	sessionOf := func(t *testing.T, tok string) uuid.UUID {
		return uuid.MustParse(parseTestClaims(t, tok)["jti"].(string))
	}

	t.Run("rotates_the_refresh_token", func(t *testing.T) {
		svc, _, refresh := setup(t)
		res, err := svc.RefreshToken(ctx, refresh)
		require.NoError(t, err)
		assert.NotEmpty(t, res.AccessToken)
		assert.Equal(t, 900, res.ExpiresIn)
		require.NotEmpty(t, res.RefreshToken)
		assert.NotEqual(t, refresh, res.RefreshToken)

		// the new one works in turn
		res2, err := svc.RefreshToken(ctx, res.RefreshToken)
		require.NoError(t, err)
		assert.NotEmpty(t, res2.RefreshToken)
	})
	t.Run("lost_answer_can_be_asked_for_again_much_later", func(t *testing.T) {
		svc, repo, refresh := setup(t)
		first, err := svc.RefreshToken(ctx, refresh)
		require.NoError(t, err)
		for range 3 {
			repo.ageRotation(sessionOf(t, refresh), 72*time.Hour)
			again, err := svc.RefreshToken(ctx, refresh)
			require.NoError(t, err)
			assert.NotEmpty(t, again.AccessToken)
			assert.Equal(t, first.RefreshToken, again.RefreshToken, "every holder ends up with the same token")
		}
		_, err = svc.RefreshToken(ctx, first.RefreshToken)
		assert.NoError(t, err, "the session is still alive")
	})
	t.Run("requests_at_once_get_the_same_token", func(t *testing.T) {
		svc, _, refresh := setup(t)
		got := make([]string, 8)
		var wg sync.WaitGroup
		for i := range got {
			wg.Go(func() {
				if res, err := svc.RefreshToken(ctx, refresh); assert.NoError(t, err) {
					got[i] = res.RefreshToken
				}
			})
		}
		wg.Wait()
		for _, token := range got {
			assert.Equal(t, got[0], token)
		}
	})
	t.Run("token_whose_replacement_was_used_ends_the_session", func(t *testing.T) {
		svc, _, refresh := setup(t)
		first, err := svc.RefreshToken(ctx, refresh)
		require.NoError(t, err)
		second, err := svc.RefreshToken(ctx, first.RefreshToken)
		require.NoError(t, err)

		_, err = svc.RefreshToken(ctx, refresh)
		assert.True(t, errs.HasCode(err, errs.CodeAuthInvalidCredentials))
		_, err = svc.RefreshToken(ctx, second.RefreshToken)
		assert.True(t, errs.HasCode(err, errs.CodeAuthInvalidCredentials), "the current token dies with the session")
	})
	t.Run("access_token_is_not_a_refresh_token", func(t *testing.T) {
		svc, _, _ := setup(t)
		access, err := svc.GenerateAccessToken(ctx, userID, 1)
		require.NoError(t, err)
		_, err = svc.RefreshToken(ctx, access)
		assert.True(t, errs.HasCode(err, errs.CodeAuthInvalidCredentials))
	})
	t.Run("invalid_token_returns_error", func(t *testing.T) {
		svc, _, _ := setup(t)
		result, err := svc.RefreshToken(ctx, "bad.token.here")
		assert.True(t, errs.HasCode(err, errs.CodeAuthInvalidCredentials))
		assert.Nil(t, result)
	})
	t.Run("logout_ends_only_that_session", func(t *testing.T) {
		svc, _, refresh := setup(t)
		_, other, err := svc.IssueTokens(ctx, user)
		require.NoError(t, err)

		require.NoError(t, svc.Logout(ctx, refresh))
		_, err = svc.RefreshToken(ctx, refresh)
		assert.True(t, errs.HasCode(err, errs.CodeAuthInvalidCredentials))
		_, err = svc.RefreshToken(ctx, other)
		assert.NoError(t, err)
	})
	t.Run("logout_ignores_a_bad_token", func(t *testing.T) {
		svc, _, _ := setup(t)
		assert.NoError(t, svc.Logout(ctx, "bad.token.here"))
	})
	t.Run("logout_all_ends_every_session_and_bumps_version", func(t *testing.T) {
		svc, repo, refresh := setup(t)
		svc.dbTxn = fakeDBTxn{}
		repo.On("UpdateTokenVersion", mock.Anything, userID).Return(nil).Once()
		require.NoError(t, svc.LogoutAll(ctx, userID))
		_, err := svc.RefreshToken(ctx, refresh)
		assert.True(t, errs.HasCode(err, errs.CodeAuthInvalidCredentials))
		repo.AssertExpectations(t)
	})
	t.Run("user_lookup_failure_is_not_a_logout", func(t *testing.T) {
		repo := &mockAuthRepo{}
		svc := newAuthSvcForTest(repo)
		_, refresh, err := svc.IssueTokens(ctx, user)
		require.NoError(t, err)
		repo.On("FindByID", mock.Anything, userID).Return(nil, assert.AnError)
		result, err := svc.RefreshToken(ctx, refresh)
		assert.Error(t, err)
		assert.False(t, errs.HasCode(err, errs.CodeAuthInvalidCredentials))
		assert.Nil(t, result)
	})
}

func TestAuthService_RefreshToken_NilUser(t *testing.T) {
	repo := &mockAuthRepo{}
	svc := newAuthSvcForTest(repo)
	userID := uuid.New()
	_, refreshTok, err := svc.IssueTokens(context.Background(), &model.AuthUser{ID: userID})
	assert.NoError(t, err)

	repo.On("FindByID", mock.Anything, userID).Return((*model.AuthUser)(nil), nil)

	result, err := svc.RefreshToken(context.Background(), refreshTok)
	assert.Error(t, err)
	assert.Nil(t, result)
	repo.AssertExpectations(t)
}
