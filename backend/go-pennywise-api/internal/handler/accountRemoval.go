package handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

type AccountRemoval struct{ Service service.AccountRemoval }

func (h AccountRemoval) Usage(c *gin.Context) {
	if id, ok := pathUUID(c, "id", "invalid account id"); ok {
		usage, err := h.Service.Usage(c.Request.Context(), id)
		h.answer(c, usage, err)
	}
}

func (h AccountRemoval) Delete(c *gin.Context) {
	if id, ok := pathUUID(c, "id", "invalid account id"); ok {
		h.answer(c, gin.H{"deleted": true}, h.Service.Delete(c.Request.Context(), id))
	}
}

func (h AccountRemoval) answer(c *gin.Context, body any, err error) {
	switch {
	case err == nil:
		c.JSON(http.StatusOK, body)
	case errors.Is(err, repository.ErrNotFound):
		refuse(c, http.StatusNotFound, "account not found")
	case errors.Is(err, repository.ErrInUse):
		c.JSON(http.StatusConflict, gin.H{"error": "This account is still in use, so it can't be deleted.", "code": "account_in_use"})
	default:
		logger.Logger(c.Request.Context()).Error("account removal failed", "error", err)
		refuse(c, http.StatusInternalServerError, "Could not check or delete this account. Try again.")
	}
}
