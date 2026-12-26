package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/config"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
)

type AuthService interface {
	LoginWithGoogle(ctx context.Context, req model.GoogleLoginRequest) (*model.AuthUserResponse, string, string, error)
	GenerateAccessToken(ctx context.Context, userID uuid.UUID, version int) (string, error)
	// IssueTokens signs the user in on a new device: an access token and a
	// refresh token backed by a new refresh session.
	IssueTokens(ctx context.Context, user *model.AuthUser) (accessToken, refreshToken string, err error)
	ValidateToken(ctx context.Context, tokenString string) (*jwt.Token, error)
	GetUserById(ctx context.Context, userID uuid.UUID) (*model.AuthUser, error)
	GetCurrentUser(ctx context.Context, userID uuid.UUID) (*model.CurrentAuthUserResponse, error)
	// GetGoogleUserByEmail is for in-process callers only (the legacy Gmail
	// watch activity). No route serves it: it maps an email to a user and a
	// budget.
	GetGoogleUserByEmail(ctx context.Context, email string) (*model.GoogleUserInfo, error)
	// RefreshToken trades a refresh token for a new access token and a new
	// refresh token. The one sent stops working once the new one is used;
	// until then sending it again returns that same new one.
	RefreshToken(ctx context.Context, refreshToken string) (*model.RefreshTokenResponse, error)
	// Logout ends the session the refresh token belongs to. A token that
	// isn't valid is ignored: the device is signed out either way.
	Logout(ctx context.Context, refreshToken string) error
	// LogoutAll ends every session of the user and revokes every access
	// token issued so far.
	LogoutAll(ctx context.Context, userID uuid.UUID) error
}

const (
	accessTokenTTL  = 15 * time.Minute
	refreshTokenTTL = 30 * 24 * time.Hour

	tokenTypeAccess  = "access"
	tokenTypeRefresh = "refresh"
)

type googleUser struct {
	ID            string `json:"id"`
	Email         string `json:"email"`
	VerifiedEmail bool   `json:"verified_email"`
	Name          string `json:"name"`
	GivenName     string `json:"given_name"`
	FamilyName    string `json:"family_name"`
	Picture       string `json:"picture"`
}

type authService struct {
	config         config.Config
	repo           repository.AuthRepository
	googleProvider repository.GoogleProviderRepository
	dbTxn          repository.DBTxn
}

const googleUserInfoURL = "https://www.googleapis.com/oauth2/v2/userinfo"

// googleOAuthScopes are the scopes the Android app asks for. Login only signs
// in on either client: mailboxes connect through mail_connections.
var googleOAuthScopes = []string{"https://mail.google.com/", "https://www.googleapis.com/auth/userinfo.email"}

var googleWebLoginScopes = []string{"openid", "profile", "email"}

func (s *authService) getOauth2Config() *oauth2.Config {
	return &oauth2.Config{
		ClientID:     s.config.GoogleClientID,
		ClientSecret: s.config.GoogleClientSecret,
		// RedirectURL:  s.config.CallbackURL,
		RedirectURL: "postmessage",
		Endpoint:    google.Endpoint,
		Scopes:      googleWebLoginScopes,
	}
}

func (s *authService) getMobileOauth2Config(req model.GoogleLoginRequest) (*oauth2.Config, []oauth2.AuthCodeOption, error) {
	if req.RedirectURI == "" || req.CodeVerifier == "" {
		return nil, nil, errs.New(
			errs.CodeInvalidArgument,
			"redirectUri and codeVerifier are required for mobile Google login",
		)
	}
	if s.config.GoogleAndroidClientID == "" {
		return nil, nil, errs.New(
			errs.CodeInvalidArgument,
			"GOOGLE_ANDROID_CLIENT_ID is required for mobile Google login",
		)
	}
	return &oauth2.Config{
		ClientID:    s.config.GoogleAndroidClientID,
		RedirectURL: req.RedirectURI,
		Endpoint:    google.Endpoint,
		Scopes:      googleOAuthScopes,
	}, []oauth2.AuthCodeOption{oauth2.SetAuthURLParam("code_verifier", req.CodeVerifier)}, nil
}

func getOAuthClientTypeForLogin(req model.GoogleLoginRequest) model.GoogleOAuthClientType {
	if req.RedirectURI != "" || req.CodeVerifier != "" {
		return model.GoogleOAuthClientTypeAndroid
	}
	return model.GoogleOAuthClientTypeWeb
}

func (s *authService) getOauth2ConfigForLogin(req model.GoogleLoginRequest) (*oauth2.Config, []oauth2.AuthCodeOption, error) {
	if getOAuthClientTypeForLogin(req) == model.GoogleOAuthClientTypeAndroid {
		return s.getMobileOauth2Config(req)
	}
	return s.getOauth2Config(), nil, nil
}

func NewAuthService(
	r repository.AuthRepository,
	googleProvider repository.GoogleProviderRepository,
	dbTxn repository.DBTxn,
) AuthService {
	return &authService{dbTxn: dbTxn, repo: r, googleProvider: googleProvider, config: config.Load()}
}

func (s *authService) fetchGoogleUser(
	ctx context.Context,
	oauthConfig *oauth2.Config,
	token *oauth2.Token,
) (*googleUser, error) {
	oauthClient := oauthConfig.Client(ctx, token)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, googleUserInfoURL, nil)
	if err != nil {
		return nil, errs.Wrap(errs.CodeAuthLookupFailed, "failed to create user info request", err)
	}

	resp, err := oauthClient.Do(request)
	if err != nil {
		return nil, errs.Wrap(errs.CodeAuthLookupFailed, "failed to get user info", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, readErr := io.ReadAll(resp.Body)
		if readErr != nil {
			return nil, errs.Wrap(errs.CodeAuthLookupFailed, "failed to read google user info error response", readErr)
		}

		return nil, errs.New(
			errs.CodeAuthLookupFailed,
			"google user info request failed with status %s: %s",
			resp.Status,
			string(body),
		)
	}

	var profile googleUser
	if err := json.NewDecoder(resp.Body).Decode(&profile); err != nil {
		return nil, errs.Wrap(errs.CodeAuthLookupFailed, "failed to decode user info", err)
	}

	if profile.ID == "" {
		return nil, errs.New(errs.CodeAuthLookupFailed, "google user info missing id")
	}
	// Invites match on this email, so keep it only when Google vouches for
	// it: an unverified address could claim someone else's invites.
	if !profile.VerifiedEmail {
		profile.Email = ""
	}

	return &profile, nil
}

func (s *authService) LoginWithGoogle(
	ctx context.Context,
	req model.GoogleLoginRequest,
) (*model.AuthUserResponse, string, string, error) {
	logger := logger.Logger(ctx)
	oauthClientType := getOAuthClientTypeForLogin(req)
	oauthConfig, authCodeOptions, err := s.getOauth2ConfigForLogin(req)
	if err != nil {
		return nil, "", "", err
	}
	oauthToken, err := oauthConfig.Exchange(ctx, req.Code, authCodeOptions...)
	if err != nil {
		return nil, "", "", errs.Wrap(errs.CodeInvalidArgument, "token exchange failed", err)
	}

	googleProfile, err := s.fetchGoogleUser(ctx, oauthConfig, oauthToken)
	if err != nil {
		return nil, "", "", err
	}

	userWithCreds, err := s.googleProvider.GetUserByGoogleIDAndClientType(ctx, googleProfile.ID, oauthClientType)
	if err != nil {
		if !errors.Is(err, repository.ErrUserNotFound) {
			return nil, "", "", errs.Wrap(errs.CodeAuthLookupFailed, "failed to find user", err)
		}

		existingUser, existingErr := s.googleProvider.GetUserByGoogleID(ctx, googleProfile.ID)
		if existingErr != nil && !errors.Is(existingErr, repository.ErrUserNotFound) {
			return nil, "", "", errs.Wrap(errs.CodeAuthLookupFailed, "failed to find existing google user", existingErr)
		}

		if existingUser != nil && existingUser.AuthUser != nil {
			userWithCreds, err = s.createGoogleProviderForUser(
				ctx,
				existingUser.AuthUser,
				googleProfile,
				oauthClientType,
			)
		} else {
			userWithCreds, err = s.createGoogleUser(ctx, googleProfile, oauthClientType)
		}
		if err != nil {
			return nil, "", "", err
		}
	} else {
		data := model.GoogleProviderUser{
			OAuthClientType: oauthClientType,
			Name:            googleProfile.Name,
			Picture:         googleProfile.Picture,
		}
		err = s.googleProvider.UpdateUserByGoogleIDAndClientType(ctx, googleProfile.ID, oauthClientType, &data)
		if err != nil {
			return nil, "", "", err
		}
		if userWithCreds.GoogleProvider != nil {
			userWithCreds.GoogleProvider.OAuthClientType = oauthClientType
			userWithCreds.GoogleProvider.Name = googleProfile.Name
			userWithCreds.GoogleProvider.Picture = googleProfile.Picture
		}
	}
	logger.Info("user found", "authUserId", userWithCreds.AuthUser.ID)

	accessToken, refreshToken, err := s.IssueTokens(ctx, userWithCreds.AuthUser)
	if err != nil {
		return nil, "", "", err
	}

	resUser := model.AuthUserResponse{
		ID:      userWithCreds.AuthUser.ID,
		Email:   userWithCreds.GoogleProvider.Email,
		Name:    userWithCreds.GoogleProvider.Name,
		Picture: userWithCreds.GoogleProvider.Picture,
	}
	return &resUser, accessToken, refreshToken, nil
}

func (s *authService) createGoogleUser(
	ctx context.Context,
	profile *googleUser,
	oauthClientType model.GoogleOAuthClientType,
) (*model.UserWithCredentials, error) {
	log := logger.Logger(ctx)
	oauthClientType = model.NormalizeGoogleOAuthClientType(oauthClientType)
	log.Info("creating new google user", "googleId", profile.ID, "oauthClientType", oauthClientType)

	var result *model.UserWithCredentials
	err := s.dbTxn.Do(ctx, func(ctx context.Context) error {
		authUser, err := s.repo.CreateUser(ctx)
		if err != nil {
			return errs.Wrap(errs.CodeAuthCreateFailed, "failed to create auth user", err)
		}

		userWithCreds, err := s.googleProvider.Create(
			ctx, authUser.ID,
			profile.ID, oauthClientType, profile.Name, profile.Picture, profile.Email,
		)
		if err != nil {
			return errs.Wrap(errs.CodeAuthCreateFailed, "failed to create google provider user", err)
		}

		userWithCreds.AuthUser = authUser
		result = userWithCreds
		return nil
	})
	if err != nil {
		return nil, err
	}

	log.Info("google user created", "authUserId", result.AuthUser.ID)
	return result, nil
}

func (s *authService) createGoogleProviderForUser(
	ctx context.Context,
	authUser *model.AuthUser,
	profile *googleUser,
	oauthClientType model.GoogleOAuthClientType,
) (*model.UserWithCredentials, error) {
	oauthClientType = model.NormalizeGoogleOAuthClientType(oauthClientType)
	log := logger.Logger(ctx)
	log.Info("creating google provider for existing user", "authUserId", authUser.ID, "googleId", profile.ID, "oauthClientType", oauthClientType)

	var result *model.UserWithCredentials
	err := s.dbTxn.Do(ctx, func(ctx context.Context) error {
		userWithCreds, err := s.googleProvider.Create(
			ctx, authUser.ID,
			profile.ID, oauthClientType, profile.Name, profile.Picture, profile.Email,
		)
		if err != nil {
			return errs.Wrap(errs.CodeAuthCreateFailed, "failed to create google provider user", err)
		}

		userWithCreds.AuthUser = authUser
		result = userWithCreds
		return nil
	})
	if err != nil {
		return nil, err
	}

	log.Info("google provider created", "authUserId", result.AuthUser.ID, "oauthClientType", oauthClientType)
	return result, nil
}

func (s *authService) GenerateAccessToken(ctx context.Context, userID uuid.UUID, version int) (string, error) {
	now := time.Now()
	t := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub":     userID.String(),
		"iss":     "pennywise",
		"typ":     tokenTypeAccess,
		"exp":     now.Add(accessTokenTTL).Unix(),
		"version": version, // must match auth_users.token_version
		"iat":     now.Unix(),
	})
	return t.SignedString([]byte(s.config.JWTSecret))
}

// signRefreshToken signs a refresh token for a session. nonce makes every
// token distinct, even two signed in the same second. The same arguments
// always give the same token.
func (s *authService) signRefreshToken(userID, sessionID uuid.UUID, nonce string, expiresAt time.Time) (string, error) {
	t := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub":   userID.String(),
		"iss":   "pennywise",
		"typ":   tokenTypeRefresh,
		"jti":   sessionID.String(),
		"nonce": nonce,
		"exp":   expiresAt.Unix(),
		"iat":   expiresAt.Add(-refreshTokenTTL).Unix(),
	})
	return t.SignedString([]byte(s.config.JWTSecret))
}

// nextRefreshToken is the token that replaces refreshToken. It is derived
// from it, so a client that never got the answer to a refresh can ask again
// and get the same token, though only its hash is stored.
func (s *authService) nextRefreshToken(refreshToken string, session *model.RefreshSession, expiresAt time.Time) (string, error) {
	mac := hmac.New(sha256.New, []byte(s.config.JWTSecret))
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

func (s *authService) IssueTokens(ctx context.Context, user *model.AuthUser) (string, string, error) {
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

func (s *authService) ValidateToken(ctx context.Context, tokenString string) (*jwt.Token, error) {
	token, err := jwt.Parse(tokenString, func(token *jwt.Token) (any, error) {
		return []byte(s.config.JWTSecret), nil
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

func (s *authService) GetUserById(ctx context.Context, userID uuid.UUID) (*model.AuthUser, error) {
	user, err := s.repo.FindByID(ctx, userID)
	if err != nil {
		return nil, errs.Wrap(errs.CodeAuthLookupFailed, "failed to get user by ID", err)
	}
	return user, nil
}

func (s *authService) GetCurrentUser(ctx context.Context, userID uuid.UUID) (*model.CurrentAuthUserResponse, error) {
	user, err := s.repo.GetUserWithProviders(ctx, userID)
	if err != nil {
		return nil, err
	}

	for i := range user.Providers {
		provider := &user.Providers[i]
		switch provider.ProviderType {
		case model.GoogleAuthProviderType:
			provider.OAuthClientType = model.NormalizeGoogleOAuthClientType(provider.OAuthClientType)
			googleUser, err := s.googleProvider.GetUserByGoogleIDAndClientType(ctx, provider.ProviderID, provider.OAuthClientType)
			if err != nil {
				return nil, err
			}
			if googleUser.GoogleProvider == nil {
				continue
			}

			googleProvider := googleUser.GoogleProvider
			provider.Name = googleProvider.Name
			provider.Email = googleProvider.Email
			provider.Picture = googleProvider.Picture

			if user.Picture == "" && googleProvider.Picture != "" {
				user.Picture = googleProvider.Picture
			}
			if user.Email == "" && googleProvider.Email != "" {
				user.Email = googleProvider.Email
			}
			if user.Name == "" && googleProvider.Name != "" {
				user.Name = googleProvider.Name
			}
		}
	}

	return user, nil
}

// parseRefreshToken checks the signature, expiry and type of a refresh
// token and returns its user and session.
func (s *authService) parseRefreshToken(ctx context.Context, refreshToken string) (uuid.UUID, uuid.UUID, error) {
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

func (s *authService) RefreshToken(ctx context.Context, refreshToken string) (*model.RefreshTokenResponse, error) {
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
func (s *authService) liveRefreshSession(ctx context.Context, sessionID, userID uuid.UUID) (*model.RefreshSession, error) {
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
func (s *authService) replaceRefreshToken(ctx context.Context, session *model.RefreshSession, refreshToken string) (string, error) {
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

func (s *authService) Logout(ctx context.Context, refreshToken string) error {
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

func (s *authService) LogoutAll(ctx context.Context, userID uuid.UUID) error {
	return s.dbTxn.Do(ctx, func(ctx context.Context) error {
		if err := s.repo.RevokeUserRefreshSessions(ctx, userID); err != nil {
			return err
		}
		return s.repo.UpdateTokenVersion(ctx, userID)
	})
}

func (s *authService) GetGoogleUserByEmail(ctx context.Context, email string) (*model.GoogleUserInfo, error) {
	return s.googleProvider.GetUserByEmail(ctx, email)
}
