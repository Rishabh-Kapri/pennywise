package main

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestPrivatePreview(t *testing.T) {
	cfg := config.Config{DemoMode: true, Domain: "private.test", DatabaseURL: "postgres://localhost/pwpriv_branch", JobDriver: "postgres"}
	require.Error(t, configurePreview(&cfg))
	cfg.PrivatePreview = true
	require.Error(t, configurePreview(&cfg))
	for _, invalid := range []string{"!", "ICA=", "YQpi"} {
		cfg.PreviewPasswordB64 = invalid
		require.Error(t, configurePreview(&cfg))
	}
	const password = `demo $#!:"'\=+@`
	cfg.PreviewPasswordB64 = base64.StdEncoding.EncodeToString([]byte(password))
	require.NoError(t, configurePreview(&cfg))
	require.Equal(t, password, cfg.PreviewPassword)
	require.Empty(t, cfg.JobDriver)

	r := gin.New()
	r.Use(privatePreviewGate(cfg.PreviewPassword))
	for _, path := range []string{"/api/auth/demo", "/api/auth/google", "/api/mail-connections/:id", "/api/auth/refresh"} {
		r.POST(path, func(c *gin.Context) { c.Status(http.StatusNoContent) })
	}
	for _, test := range []struct {
		path, password string
		status         int
	}{
		{"/api/auth/demo", "", 401},
		{"/api/auth/demo", "wrong", 401},
		{"/api/auth/demo", cfg.PreviewPassword, 204},
		{"/api/auth/google", cfg.PreviewPassword, 404},
		{"/api/mail-connections/1", cfg.PreviewPassword, 404},
		{"/api/auth/refresh", "", 204},
	} {
		req := httptest.NewRequest(http.MethodPost, test.path, nil)
		if test.password != "" {
			req.SetBasicAuth("preview", test.password)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		require.Equal(t, test.status, w.Code, test.path)
		if test.status == 401 {
			require.Contains(t, w.Header().Get("WWW-Authenticate"), "Basic")
		}
	}
}
