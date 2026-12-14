package model

import (
	"time"

	"github.com/google/uuid"
)

type AuthProviderType string
type GoogleOAuthClientType string

const (
	GoogleAuthProviderType AuthProviderType = "google"

	GoogleOAuthClientTypeWeb     GoogleOAuthClientType = "web"
	GoogleOAuthClientTypeAndroid GoogleOAuthClientType = "android"
)

func NormalizeGoogleOAuthClientType(clientType GoogleOAuthClientType) GoogleOAuthClientType {
	if clientType == GoogleOAuthClientTypeAndroid {
		return GoogleOAuthClientTypeAndroid
	}
	return GoogleOAuthClientTypeWeb
}

// AuthUser represents an authenticated internal user
// The user is linked to an auth provider (eg, Google, Email, etc)
type AuthUser struct {
	ID               uuid.UUID `json:"id"`
	TokenVersion     int       `json:"tokenVersion"`
	RefreshTokenHash *string   `json:"refreshTokenHash"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt"`
	Deleted          bool      `json:"deleted"`
}

// RefreshSession is one signed-in device. TokenHash is a SHA-256 (hex) of
// the device's current refresh token; PreviousHash is the one it replaced,
// accepted for a few seconds after RotatedAt.
type RefreshSession struct {
	ID           uuid.UUID
	UserID       uuid.UUID
	TokenHash    string
	PreviousHash *string
	RotatedAt    *time.Time
	ExpiresAt    time.Time
	RevokedAt    *time.Time
	CreatedAt    time.Time
}

type GoogleProviderUser struct {
	ID              string                `json:"id"` // the Google user ID
	OAuthClientType GoogleOAuthClientType `json:"oauthClientType"`
	Name            string                `json:"name"`
	Picture         string                `json:"picture"`
	Email           string                `json:"email"`
	CreatedAt       time.Time             `json:"createdAt"`
	UpdatedAt       time.Time             `json:"updatedAt"`
	Deleted         bool                  `json:"deleted"`
}

type UserWithCredentials struct {
	AuthUser       *AuthUser           `json:"authUser"`
	GoogleProvider *GoogleProviderUser `json:"googleProvider"`
	// add more auth providers here as support is added
}

// AuthUserResponse is returned to frontend after login
type AuthUserResponse struct {
	ID      uuid.UUID `json:"id"`
	Email   string    `json:"email"`
	Name    string    `json:"name"`
	Picture string    `json:"picture,omitempty"`
}

type AuthProviderUserResponse struct {
	ProviderType    AuthProviderType      `json:"providerType"`
	ProviderID      string                `json:"providerId"`
	OAuthClientType GoogleOAuthClientType `json:"oauthClientType,omitempty"`
	Email           string                `json:"email,omitempty"`
	Name            string                `json:"name,omitempty"`
	Picture         string                `json:"picture,omitempty"`

	VerifiedAt time.Time `json:"verifiedAt"`
}

type CurrentAuthUserResponse struct {
	ID        uuid.UUID                  `json:"id"`
	Email     string                     `json:"email"`
	Name      string                     `json:"name"`
	Picture   string                     `json:"picture,omitempty"`
	CreatedAt time.Time                  `json:"createdAt"`
	UpdatedAt time.Time                  `json:"updatedAt"`
	Providers []AuthProviderUserResponse `json:"providers"`
}

// GoogleLoginRequest is the request body for Google login
type GoogleLoginRequest struct {
	// Credential string `json:"credential" binding:"required"`
	Code         string `json:"code" binding:"required"`
	RedirectURI  string `json:"redirectUri,omitempty"`
	CodeVerifier string `json:"codeVerifier,omitempty"`
}

// LoginResponse is returned after successful authentication
type LoginResponse struct {
	User         AuthUserResponse `json:"user"`
	AccessToken  string           `json:"accessToken"`
	RefreshToken string           `json:"refreshToken"`
	ExpiresIn    int              `json:"expiresIn"` // seconds
}

// RefreshTokenRequest is the request body for token refresh
type RefreshTokenRequest struct {
	RefreshToken string `json:"refreshToken" binding:"required"`
}

// RefreshTokenResponse is returned after successful token refresh
type RefreshTokenResponse struct {
	AccessToken string `json:"accessToken"`
	// RefreshToken replaces the one sent, which no longer works. Empty when
	// another request rotated the session a moment ago: keep the newest
	// token you hold.
	RefreshToken string `json:"refreshToken,omitempty"`
	ExpiresIn    int    `json:"expiresIn"`
}

// GoogleUserInfo is returned for internal service lookups by email.
// Contains google provider data plus the user's budget context. The Gmail
// fields are always empty: Gmail access moved to mail_connections, and they stay
// only until the Temporal workflows that read them are removed.
type GoogleUserInfo struct {
	GoogleID        string                `json:"googleId"`
	OAuthClientType GoogleOAuthClientType `json:"oauthClientType"`
	Email           string                `json:"email"`
	GmailHistoryID  uint64                `json:"gmailHistoryId"`
	RefreshToken    string                `json:"refreshToken"`
	LastGmailSync   *time.Time            `json:"lastGmailSync"`
	UserID          uuid.UUID             `json:"userId"`
	BudgetID        uuid.UUID             `json:"budgetId"`
}
