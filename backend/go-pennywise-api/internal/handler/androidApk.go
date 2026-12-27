package handler

import (
	"encoding/json"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

type androidApk struct {
	Version   string `json:"version"`
	URL       string `json:"url"`
	ExpiresAt string `json:"expiresAt"`
}

// AndroidApk serves the newest preview APK's link (ANDROID_APK, written by
// android-frontend/scripts/releasePreview.mjs), or null when there is none.
// The link isn't public, and anyone can sign in as the demo user, so that
// account gets null too.
func AndroidApk(value string, isDemoUser service.IsDemoUser) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx := c.Request.Context()
		c.Header("Cache-Control", "private, no-store")
		user, err := utils.UserIDFromContext(ctx)
		if value == "" || err != nil || isDemoUser(ctx, user) {
			c.JSON(http.StatusOK, nil)
			return
		}
		var apk androidApk
		if err := json.Unmarshal([]byte(value), &apk); err != nil || apk.Version == "" || apk.URL == "" {
			logger.Logger(ctx).Error("ANDROID_APK is not a valid APK link")
			c.JSON(http.StatusOK, nil)
			return
		}
		c.JSON(http.StatusOK, apk)
	}
}
