package handler

import (
	"context"
	"errors"
	"net/http"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/memory"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// Memory is what people see of the agent's memory, and how they change it.
type Memory struct{ Merchants memory.Merchants }

// List returns what was learned.
func (h Memory) List(c *gin.Context) {
	h.run(c, func(ctx context.Context, budgetID, userID uuid.UUID) (any, error) {
		return h.Merchants.Learned(ctx, budgetID, userID)
	})
}

// Correct says what is right instead. No categoryId: it depends on the payment.
func (h Memory) Correct(c *gin.Context) {
	var body struct {
		CategoryID *uuid.UUID `json:"categoryId"`
	}
	h.change(c, &body, func(ctx context.Context, budgetID, userID, id uuid.UUID) error {
		return h.Merchants.Correct(ctx, budgetID, userID, id, body.CategoryID)
	})
}

// Forget drops it with every answer behind it.
func (h Memory) Forget(c *gin.Context) {
	h.change(c, nil, h.Merchants.Forget)
}

// Question is what to ask about a payment just filed, null when nothing.
func (h Memory) Question(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Error while parsing id"})
		return
	}
	h.run(c, func(ctx context.Context, budgetID, userID uuid.UUID) (any, error) {
		return h.Merchants.Question(ctx, budgetID, userID, id)
	})
}

// Say answers it.
func (h Memory) Say(c *gin.Context) {
	var body struct {
		Applies model.MemoryApplies `json:"applies"`
	}
	h.change(c, &body, func(ctx context.Context, budgetID, userID, id uuid.UUID) error {
		return h.Merchants.Say(ctx, budgetID, userID, id, body.Applies)
	})
}

func (h Memory) change(c *gin.Context, body any, do func(ctx context.Context, budgetID, userID, id uuid.UUID) error) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil || body != nil && c.ShouldBindJSON(body) != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "That request isn't valid."})
		return
	}
	h.run(c, func(ctx context.Context, budgetID, userID uuid.UUID) (any, error) {
		return gin.H{"ok": true}, do(ctx, budgetID, userID, id)
	})
}

func (h Memory) run(c *gin.Context, do func(ctx context.Context, budgetID, userID uuid.UUID) (any, error)) {
	ctx := c.Request.Context()
	userID, err := utils.UserIDFromContext(ctx)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "user not authenticated"})
		return
	}
	out, err := do(ctx, utils.MustBudgetID(ctx), userID)
	var e *errs.Error
	switch {
	case err == nil:
		c.JSON(http.StatusOK, out)
	case errors.Is(err, repository.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "Pennywise no longer remembers that."})
	case errors.As(err, &e) && e.Code == errs.CodeInvalidArgument:
		c.JSON(http.StatusBadRequest, gin.H{"error": e.Message})
	default:
		logger.Logger(ctx).Error("memory request failed", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Pennywise couldn't look at its memory right now. Try again."})
	}
}
