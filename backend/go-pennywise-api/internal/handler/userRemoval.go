package handler

import (
	"errors"
	"net/http"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/auth"
	"github.com/gin-gonic/gin"
)

func DeleteCurrentUser(removal service.UserRemoval) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx := c.Request.Context()
		p := auth.PrincipalFromContext(ctx)
		if p == nil || p.Kind != auth.UserKind || p.UserID == nil {
			c.JSON(http.StatusForbidden, gin.H{"error": "Sign in to delete your account."})
			return
		}
		var confirm struct {
			Email string `json:"email" binding:"required"`
		}
		if err := c.ShouldBindJSON(&confirm); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Enter your email to confirm deletion."})
			return
		}
		if err := removal.Remove(ctx, *p.UserID, confirm.Email); err != nil {
			if errors.Is(err, service.ErrCannotRemoveUser) {
				c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
				return
			}
			logger.Logger(ctx).Error("account deletion failed", "error", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not delete your account. Please try again."})
			return
		}
		c.Status(http.StatusNoContent)
	}
}
