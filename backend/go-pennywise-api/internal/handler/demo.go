package handler

import (
	"context"
	"net/http"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/gin-gonic/gin"
)

type demoLogin interface {
	LoginAsDemo(ctx context.Context) (*model.AuthUserResponse, string, string, error)
}

type DemoHandler struct {
	Service demoLogin
	Enabled bool
}

// LoginAsDemo handles POST /api/auth/demo.
// The route is only registered when DEMO_MODE is enabled; the in-handler
// guard is defense-in-depth against config/build mismatches.
func (h DemoHandler) LoginAsDemo(c *gin.Context) {
	if !h.Enabled {
		refuse(c, http.StatusNotFound, "not found")
		return
	}
	user, accessToken, refreshToken, err := h.Service.LoginAsDemo(c.Request.Context())
	answerLogin(c, user, accessToken, refreshToken, err, http.StatusInternalServerError)
}
