package handler

import (
	"net/http"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/config"
	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	utils "github.com/Rishabh-Kapri/pennywise/backend/shared/utils"

	"github.com/gin-gonic/gin"
)

type AuthHandler interface {
	LoginWithGoogle(c *gin.Context)
	RefreshToken(c *gin.Context)
	Logout(c *gin.Context)
	LogoutAll(c *gin.Context)
	GetCurrentUser(c *gin.Context)
}

type authHandler struct {
	service service.AuthService
	config  config.Config
}

func NewAuthHandler(service service.AuthService) AuthHandler {
	return &authHandler{service, config.Load()}
}

// LoginWithGoogle handles POST /api/auth/google
func (h *authHandler) LoginWithGoogle(c *gin.Context) {
	var req model.GoogleLoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "code is required"})
		return
	}

	user, accessToken, refreshToken, err := h.service.LoginWithGoogle(c.Request.Context(), req)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, model.LoginResponse{
		User: model.AuthUserResponse{
			ID:      user.ID,
			Email:   user.Email,
			Name:    user.Name,
			Picture: user.Picture,
		},
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		ExpiresIn:    900, // 15 minutes in seconds
	})
}

// RefreshToken handles POST /api/auth/refresh
func (h *authHandler) RefreshToken(c *gin.Context) {
	var req model.RefreshTokenRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "refreshToken is required"})
		return
	}

	response, err := h.service.RefreshToken(c.Request.Context(), req.RefreshToken)
	logger.Logger(c.Request.Context()).Debug("refresh token response", "response", response, "error", err)
	// Clients sign the user out on a 401, so it's only for a token that's
	// really no good, never for an outage.
	if errs.HasCode(err, errs.CodeAuthInvalidCredentials) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		logger.Logger(c.Request.Context()).Error("refresh token failed", "error", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "could not refresh the session, try again"})
		return
	}

	c.JSON(http.StatusOK, response)
	// c.JSON(http.StatusOK, "ok")
}

// Logout handles POST /api/auth/logout. The body's refresh token names the
// session to end; the response is 204 whether or not it was valid.
func (h *authHandler) Logout(c *gin.Context) {
	var req model.RefreshTokenRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "refreshToken is required"})
		return
	}
	if err := h.service.Logout(c.Request.Context(), req.RefreshToken); err != nil {
		logger.Logger(c.Request.Context()).Error("logout failed", "error", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "could not log out, try again"})
		return
	}
	h.clearCookies(c)
	c.Status(http.StatusNoContent)
}

// LogoutAll handles POST /api/auth/logout-all: ends every session of the
// signed-in user and revokes their access tokens.
func (h *authHandler) LogoutAll(c *gin.Context) {
	ctx := c.Request.Context()
	userID, err := utils.UserIDFromContext(ctx)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "user not authenticated"})
		return
	}
	if err := h.service.LogoutAll(ctx, userID); err != nil {
		logger.Logger(ctx).Error("logout all failed", "error", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "could not log out, try again"})
		return
	}
	h.clearCookies(c)
	c.Status(http.StatusNoContent)
}

// GetCurrentUser handles GET /api/auth/users/me.
func (h *authHandler) GetCurrentUser(c *gin.Context) {
	ctx := c.Request.Context()
	userID, err := utils.UserIDFromContext(ctx)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "user not authenticated"})
		return
	}

	user, err := h.service.GetCurrentUser(ctx, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, user)
}

// clearCookies expires the access_token and refresh_token cookies older
// builds set. Nothing reads them now.
func (h *authHandler) clearCookies(c *gin.Context) {
	c.SetSameSite(http.SameSiteStrictMode)
	c.SetCookie("access_token", "", -1, "/", h.config.Domain, true, true)
	c.SetCookie("refresh_token", "", -1, "/", h.config.Domain, true, true)
}
