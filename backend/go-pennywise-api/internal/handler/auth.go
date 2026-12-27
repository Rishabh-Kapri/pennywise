package handler

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

type googleLogins interface {
	LoginWithGoogle(ctx context.Context, req model.GoogleLoginRequest) (*model.AuthUserResponse, string, string, error)
	GetCurrentUser(ctx context.Context, userID uuid.UUID) (*model.CurrentAuthUserResponse, error)
}

type authSessions interface {
	RefreshToken(ctx context.Context, refreshToken string) (*model.RefreshTokenResponse, error)
	Logout(ctx context.Context, refreshToken string) error
	LogoutAll(ctx context.Context, userID uuid.UUID) error
}

type AuthHandler struct {
	Logins   googleLogins
	Sessions authSessions
	// Domain is where older builds set their auth cookies.
	Domain string
}

// LoginWithGoogle handles POST /api/auth/google
func (h AuthHandler) LoginWithGoogle(c *gin.Context) {
	var req model.GoogleLoginRequest
	if !bindJSONAs(c, &req, "code is required") {
		return
	}
	user, accessToken, refreshToken, err := h.Logins.LoginWithGoogle(c.Request.Context(), req)
	answerLogin(c, user, accessToken, refreshToken, err, http.StatusUnauthorized)
}

func answerLogin(c *gin.Context, user *model.AuthUserResponse, access, refresh string, err error, errStatus int) {
	if err != nil {
		fail(c, errStatus, err)
		return
	}
	c.JSON(http.StatusOK, model.LoginResponse{
		User:         *user,
		AccessToken:  access,
		RefreshToken: refresh,
		ExpiresIn:    900, // 15 minutes in seconds
	})
}

// RefreshToken handles POST /api/auth/refresh
func (h AuthHandler) RefreshToken(c *gin.Context) {
	var req model.RefreshTokenRequest
	if !bindJSONAs(c, &req, "refreshToken is required") {
		return
	}
	response, err := h.Sessions.RefreshToken(c.Request.Context(), req.RefreshToken)
	logger.Logger(c.Request.Context()).Debug("refresh token response", "response", response, "error", err)
	// Clients sign the user out on a 401, so it's only for a token that's
	// really no good, never for an outage.
	if errs.HasCode(err, errs.CodeAuthInvalidCredentials) {
		fail(c, http.StatusUnauthorized, err)
		return
	}
	if err != nil {
		logger.Logger(c.Request.Context()).Error("refresh token failed", "error", err)
		refuse(c, http.StatusServiceUnavailable, "could not refresh the session, try again")
		return
	}
	c.JSON(http.StatusOK, response)
}

// Logout handles POST /api/auth/logout. The body's refresh token names the
// session to end; the response is 204 whether or not it was valid.
func (h AuthHandler) Logout(c *gin.Context) {
	var req model.RefreshTokenRequest
	if bindJSONAs(c, &req, "refreshToken is required") {
		h.answerLogout(c, h.Sessions.Logout(c.Request.Context(), req.RefreshToken), "logout failed")
	}
}

// LogoutAll handles POST /api/auth/logout-all: ends every session of the
// signed-in user and revokes their access tokens.
func (h AuthHandler) LogoutAll(c *gin.Context) {
	if userID, ok := currentUser(c); ok {
		h.answerLogout(c, h.Sessions.LogoutAll(c.Request.Context(), userID), "logout all failed")
	}
}

// answerLogout also expires the access_token and refresh_token cookies older
// builds set. Nothing reads them now.
func (h AuthHandler) answerLogout(c *gin.Context, err error, failure string) {
	if err != nil {
		logger.Logger(c.Request.Context()).Error(failure, "error", err)
		refuse(c, http.StatusServiceUnavailable, "could not log out, try again")
		return
	}
	c.SetSameSite(http.SameSiteStrictMode)
	c.SetCookie("access_token", "", -1, "/", h.Domain, true, true)
	c.SetCookie("refresh_token", "", -1, "/", h.Domain, true, true)
	c.Status(http.StatusNoContent)
}

// GetCurrentUser handles GET /api/auth/users/me.
func (h AuthHandler) GetCurrentUser(c *gin.Context) {
	if userID, ok := currentUser(c); ok {
		user, err := h.Logins.GetCurrentUser(c.Request.Context(), userID)
		answer(c, http.StatusOK, user, err, http.StatusNotFound)
	}
}
