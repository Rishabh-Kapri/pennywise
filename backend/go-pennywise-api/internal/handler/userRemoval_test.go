package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/auth"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestDeleteUserRejectsNonInteractiveCredentialsAndMissingConfirmation(t *testing.T) {
	id := uuid.New()
	for _, tc := range []struct {
		kind   auth.Kind
		status int
	}{
		{auth.APIKeyKind, http.StatusForbidden},
		{auth.ServiceKind, http.StatusForbidden},
		{auth.UserKind, http.StatusBadRequest},
	} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		ctx := auth.WithPrincipal(t.Context(), &auth.Principal{Kind: tc.kind, UserID: &id})
		c.Request = httptest.NewRequestWithContext(ctx, http.MethodDelete, "/api/auth/users/me", strings.NewReader("{}"))
		DeleteCurrentUser(service.UserRemoval{})(c)
		require.Equal(t, tc.status, w.Code)
	}
}
