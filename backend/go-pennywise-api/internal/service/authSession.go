package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

const (
	accessTokenTTL   = 15 * time.Minute
	refreshTokenTTL  = 30 * 24 * time.Hour
	tokenTypeAccess  = "access"
	tokenTypeRefresh = "refresh"
)

// AuthSessions keeps people signed in: short-lived access tokens, and refresh
// tokens each backed by a stored session.
type AuthSessions struct {
	secret []byte
	repo   repository.AuthRepository
	dbTxn  repository.DBTxn
}

func NewAuthSessions(jwtSecret string, repo repository.AuthRepository, dbTxn repository.DBTxn) *AuthSessions {
	return &AuthSessions{secret: []byte(jwtSecret), repo: repo, dbTxn: dbTxn}
}

func (s *AuthSessions) GenerateAccessToken(ctx context.Context, userID uuid.UUID, version int) (string, error) {
	now := time.Now()
	t := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub":     userID.String(),
		"iss":     "pennywise",
		"typ":     tokenTypeAccess,
		"exp":     now.Add(accessTokenTTL).Unix(),
		"version": version, // must match auth_users.token_version
		"iat":     now.Unix(),
	})
	return t.SignedString(s.secret)
}

// signRefreshToken signs a refresh token for a session. nonce makes every
// token distinct, even two signed in the same second. The same arguments
// always give the same token.
func (s *AuthSessions) signRefreshToken(userID, sessionID uuid.UUID, nonce string, expiresAt time.Time) (string, error) {
	t := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub":   userID.String(),
		"iss":   "pennywise",
		"typ":   tokenTypeRefresh,
		"jti":   sessionID.String(),
		"nonce": nonce,
		"exp":   expiresAt.Unix(),
		"iat":   expiresAt.Add(-refreshTokenTTL).Unix(),
	})
	return t.SignedString(s.secret)
}

// nextRefreshToken is the token that replaces refreshToken. It is derived
// from it, so a client that never got the answer to a refresh can ask again
// and get the same token, though only its hash is stored.
func (s *AuthSessions) nextRefreshToken(refreshToken string, session *model.RefreshSession, expiresAt time.Time) (string, error) {
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte("next refresh token:" + refreshToken))
	next, err := s.signRefreshToken(session.UserID, session.ID, hex.EncodeToString(mac.Sum(nil)), expiresAt)
	if err != nil {
		return "", errs.Wrap(errs.CodeAuthCreateFailed, "failed to generate refresh token", err)
	}
	return next, nil
}

func hashRefreshToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func sameHash(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// IssueTokens signs the user in on a new device: an access token and a
// refresh token backed by a new refresh session.
func (s *AuthSessions) IssueTokens(ctx context.Context, user *model.AuthUser) (string, string, error) {
	accessToken, err := s.GenerateAccessToken(ctx, user.ID, user.TokenVersion)
	if err != nil {
		return "", "", errs.Wrap(errs.CodeAuthCreateFailed, "failed to generate access token", err)
	}
	session := &model.RefreshSession{
		ID:        uuid.New(),
		UserID:    user.ID,
		ExpiresAt: time.Now().Add(refreshTokenTTL),
	}
	refreshToken, err := s.signRefreshToken(user.ID, session.ID, uuid.NewString(), session.ExpiresAt)
	if err != nil {
		return "", "", errs.Wrap(errs.CodeAuthCreateFailed, "failed to generate refresh token", err)
	}
	session.TokenHash = hashRefreshToken(refreshToken)
	if err := s.repo.CreateRefreshSession(ctx, session); err != nil {
		return "", "", errs.Wrap(errs.CodeAuthCreateFailed, "failed to save refresh session", err)
	}
	return accessToken, refreshToken, nil
}

func (s *AuthSessions) ValidateToken(ctx context.Context, tokenString string) (*jwt.Token, error) {
	token, err := jwt.Parse(tokenString, func(token *jwt.Token) (any, error) {
		return s.secret, nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}))
	if err != nil {
		logger.Logger(ctx).Debug("token parse failed", "error", err)
		return nil, err
	}

	logger.Logger(ctx).Debug("token parsed", "valid", token.Valid)
	if !token.Valid {
		return nil, errors.New("invalid token")
	}
	return token, nil
}

// parseRefreshToken checks the signature, expiry and type of a refresh
// token and returns its user and session.
func (s *AuthSessions) parseRefreshToken(ctx context.Context, refreshToken string) (uuid.UUID, uuid.UUID, error) {
	token, err := s.ValidateToken(ctx, refreshToken)
	if err != nil {
		return uuid.Nil, uuid.Nil, errs.Wrap(errs.CodeAuthInvalidCredentials, "invalid refresh token", err)
	}
	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok || claims["typ"] != tokenTypeRefresh {
		return uuid.Nil, uuid.Nil, errs.New(errs.CodeAuthInvalidCredentials, "not a refresh token")
	}
	sub, err := claims.GetSubject()
	if err != nil {
		return uuid.Nil, uuid.Nil, errs.Wrap(errs.CodeAuthInvalidCredentials, "invalid refresh token claims", err)
	}
	userID, err := uuid.Parse(sub)
	if err != nil {
		return uuid.Nil, uuid.Nil, errs.Wrap(errs.CodeAuthInvalidCredentials, "invalid user ID in refresh token", err)
	}
	jti, _ := claims["jti"].(string)
	sessionID, err := uuid.Parse(jti)
	if err != nil {
		return uuid.Nil, uuid.Nil, errs.Wrap(errs.CodeAuthInvalidCredentials, "invalid session in refresh token", err)
	}
	return userID, sessionID, nil
}

// RefreshToken returns the same replacement on retry until it is used.
func (s *AuthSessions) RefreshToken(ctx context.Context, refreshToken string) (*model.RefreshTokenResponse, error) {
	userID, sessionID, err := s.parseRefreshToken(ctx, refreshToken)
	if err != nil {
		return nil, err
	}

	session, err := s.liveRefreshSession(ctx, sessionID, userID)
	if err != nil {
		return nil, err
	}

	user, err := s.repo.FindByID(ctx, userID)
	if errors.Is(err, repository.ErrUserNotFound) {
		return nil, errs.Wrap(errs.CodeAuthInvalidCredentials, "user not found", err)
	}
	if err != nil {
		return nil, errs.Wrap(errs.CodeAuthLookupFailed, "failed to fetch user for refresh token", err)
	}
	if user == nil {
		return nil, errs.New(errs.CodeAuthInvalidCredentials, "user not found")
	}

	next, err := s.replaceRefreshToken(ctx, session, refreshToken)
	if err != nil {
		return nil, err
	}
	access, err := s.GenerateAccessToken(ctx, user.ID, user.TokenVersion)
	if err != nil {
		return nil, errs.Wrap(errs.CodeAuthCreateFailed, "failed to generate new access token", err)
	}
	return &model.RefreshTokenResponse{
		AccessToken:  access,
		RefreshToken: next,
		ExpiresIn:    int(accessTokenTTL.Seconds()),
	}, nil
}

// liveRefreshSession returns the user's session, or invalid credentials when
// it has ended.
func (s *AuthSessions) liveRefreshSession(ctx context.Context, sessionID, userID uuid.UUID) (*model.RefreshSession, error) {
	session, err := s.repo.GetRefreshSession(ctx, sessionID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, errs.New(errs.CodeAuthInvalidCredentials, "session not found")
	}
	if err != nil {
		return nil, errs.Wrap(errs.CodeAuthLookupFailed, "failed to look up refresh session", err)
	}
	if session.UserID != userID || session.RevokedAt != nil || !time.Now().Before(session.ExpiresAt) {
		return nil, errs.New(errs.CodeAuthInvalidCredentials, "session has ended, please login again")
	}
	return session, nil
}

// replaceRefreshToken returns the token that takes over from refreshToken.
//
// A client can lose the answer: the network drops it, or Android kills the
// app before it's saved. It then still holds the token just replaced, however
// much later it comes back, and gets the same replacement again. Only a token
// from before that is treated as stolen, since its replacement has been used.
func (s *AuthSessions) replaceRefreshToken(ctx context.Context, session *model.RefreshSession, refreshToken string) (string, error) {
	hash := hashRefreshToken(refreshToken)
	if sameHash(hash, session.TokenHash) {
		// Whole seconds, as in the token, so the stored time gives the same token.
		expiresAt := time.Now().Add(refreshTokenTTL).Truncate(time.Second)
		next, err := s.nextRefreshToken(refreshToken, session, expiresAt)
		if err != nil {
			return "", err
		}
		rotated, err := s.repo.RotateRefreshSession(ctx, session.ID, hash, hashRefreshToken(next), expiresAt)
		if err != nil {
			return "", errs.Wrap(errs.CodeAuthLookupFailed, "failed to rotate refresh session", err)
		}
		if rotated {
			return next, nil
		}
		// Another request with this token got there first, or the session ended.
		if session, err = s.liveRefreshSession(ctx, session.ID, session.UserID); err != nil {
			return "", err
		}
	}

	if session.PreviousHash != nil && sameHash(hash, *session.PreviousHash) {
		next, err := s.nextRefreshToken(refreshToken, session, session.ExpiresAt)
		if err != nil {
			return "", err
		}
		if sameHash(hashRefreshToken(next), session.TokenHash) {
			return next, nil
		}
	}

	if err := s.repo.RevokeRefreshSession(ctx, session.ID); err != nil {
		logger.Logger(ctx).Error("revoke reused refresh session", "session_id", session.ID, "error", err)
	}
	logger.Logger(ctx).Warn("old refresh token reused, session revoked", "user_id", session.UserID, "session_id", session.ID)
	return "", errs.New(errs.CodeAuthInvalidCredentials, "session has ended, please login again")
}

// Logout ends the session the refresh token belongs to. A token that
// isn't valid is ignored: the device is signed out either way.
func (s *AuthSessions) Logout(ctx context.Context, refreshToken string) error {
	userID, sessionID, err := s.parseRefreshToken(ctx, refreshToken)
	if err != nil {
		return nil
	}
	session, err := s.repo.GetRefreshSession(ctx, sessionID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil
	}
	if err != nil {
		return errs.Wrap(errs.CodeAuthLookupFailed, "failed to look up refresh session", err)
	}
	hash := hashRefreshToken(refreshToken)
	current := sameHash(hash, session.TokenHash)
	previous := session.PreviousHash != nil && sameHash(hash, *session.PreviousHash)
	if session.UserID != userID || (!current && !previous) {
		return nil
	}
	return s.repo.RevokeRefreshSession(ctx, sessionID)
}

// LogoutAll ends every session of the user and revokes every access
// token issued so far.
func (s *AuthSessions) LogoutAll(ctx context.Context, userID uuid.UUID) error {
	return s.dbTxn.Do(ctx, func(ctx context.Context) error {
		if err := s.repo.RevokeUserRefreshSessions(ctx, userID); err != nil {
			return err
		}
		return s.repo.UpdateTokenVersion(ctx, userID)
	})
}
