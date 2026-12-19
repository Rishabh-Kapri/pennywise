package main

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/config"
	"github.com/gin-gonic/gin"
)

// A private database must never be served with the public demo configuration.
func configurePreview(cfg *config.Config) error {
	db, err := url.Parse(cfg.DatabaseURL)
	privateDB := err == nil && strings.HasPrefix(db.Path, "/pwpriv_")
	if !cfg.PrivatePreview {
		if privateDB || cfg.PreviewPassword != "" {
			return fmt.Errorf("private preview requires PRIVATE_PREVIEW=1")
		}
		return nil
	}
	if !privateDB || !cfg.DemoMode || len(cfg.PreviewPassword) < 24 || cfg.Domain == "" {
		return fmt.Errorf("incomplete private preview configuration")
	}
	cfg.JobDriver = ""
	cfg.DemoOpenRouterAPIKey = ""
	cfg.IngestServiceURL = ""
	cfg.CipherServiceURL = "http://127.0.0.1:1"
	return nil
}

// Only the demo login needs a browser password challenge. Subsequent API
// requests use the normal Bearer token and budget membership checks.
func privatePreviewGate(password string) gin.HandlerFunc {
	challenge := gin.BasicAuthForRealm(gin.Accounts{"preview": password}, "Private Pennywise preview")
	return func(c *gin.Context) {
		path := c.FullPath()
		if path == "/api/auth/demo" {
			challenge(c)
			return
		}
		for _, prefix := range []string{"/api/auth/google", "/api/mail-connections", "/api/keys", "/api/devices", "/api/agent", "/api/geocode", "/api/ai-providers", "/api/ai-models", "/api/jobs", "/api/messages", "/api/embeddings"} {
			if path == prefix || strings.HasPrefix(path, prefix+"/") {
				c.AbortWithStatus(http.StatusNotFound)
				return
			}
		}
	}
}
