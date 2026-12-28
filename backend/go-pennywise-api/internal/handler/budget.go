package handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

type BudgetHandler struct{ Service service.BudgetService }

func (h BudgetHandler) List(c *gin.Context) {
	userID, ok := currentUser(c)
	if !ok {
		return
	}
	budgets, err := h.Service.GetAll(c.Request.Context(), userID)
	if budgets == nil {
		budgets = []model.Budget{} // a new user: clients expect a list, not null
	}
	answer(c, http.StatusOK, budgets, err, http.StatusInternalServerError)
}

func (h BudgetHandler) Create(c *gin.Context) {
	var body model.CreateBudgetRequest
	userID, ok := currentUser(c)
	if !ok || !bindJSON(c, &body) {
		return
	}
	budget, err := h.Service.Create(c.Request.Context(), body, userID)
	answer(c, http.StatusCreated, budget, err, http.StatusBadRequest)
}

// UpdateById is PATCH /budgets/:id: rename (owner) and select (any member).
func (h BudgetHandler) UpdateById(c *gin.Context) {
	userID, ok := currentUser(c)
	if !ok {
		return
	}
	var body model.UpdateBudgetRequest
	id, ok := pathUUID(c, "id", "error while parsing ID")
	if !ok || !bindJSON(c, &body) {
		return
	}
	answerStatus(c, http.StatusOK, nil, h.Service.Update(c.Request.Context(), userID, id, body))
}

// answerStatus sends body with status, or the error with the status an
// errs.Error carries (500 when it has none) and its code.
func answerStatus(c *gin.Context, status int, body any, err error) {
	if err == nil {
		send(c, status, body)
		return
	}
	errStatus := errs.StatusOf(err)
	if errStatus == 0 {
		errStatus = http.StatusInternalServerError
	}
	if e, ok := errors.AsType[*errs.Error](err); ok {
		c.JSON(errStatus, gin.H{"error": e.Message, "code": e.Code})
		return
	}
	fail(c, errStatus, err)
}
