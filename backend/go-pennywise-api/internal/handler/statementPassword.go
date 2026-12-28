package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
)

type StatementPasswordHandler struct{ Service *service.StatementPasswords }

// ListPasswords returns the accounts that have a statement password saved.
// The passwords themselves are never sent back.
func (h StatementPasswordHandler) ListPasswords(c *gin.Context) {
	ids, err := h.Service.Accounts(c.Request.Context())
	answerStatement(c, http.StatusOK, gin.H{"accountIds": ids}, err)
}

// SetPassword saves the password that opens an account's statement PDFs, so
// statements fetched from email can be read. An empty password removes it.
func (h StatementPasswordHandler) SetPassword(c *gin.Context) {
	var body struct {
		Password string `json:"password"`
	}
	accountID, ok := pathUUID(c, "accountId", "invalid account id")
	if !ok || !bindJSONAs(c, &body, "invalid request body") {
		return
	}
	err := h.Service.Set(c.Request.Context(), accountID, body.Password)
	answerStatement(c, http.StatusNoContent, nil, err)
}
