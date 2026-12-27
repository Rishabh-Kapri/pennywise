package handler

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

type CategoryGroupHandler struct {
	Service service.CategoryGroupService
}

func (h CategoryGroupHandler) List(c *gin.Context) {
	groups, err := h.Service.GetAll(c.Request.Context(), strings.TrimSpace(c.Query("month")))
	answer(c, http.StatusOK, groups, err, http.StatusInternalServerError)
}

func (h CategoryGroupHandler) Create(c *gin.Context) {
	var body model.CategoryGroup
	if !bindJSONOr(c, &body, http.StatusInternalServerError) {
		return
	}
	group, err := h.Service.Create(c.Request.Context(), body)
	answer(c, http.StatusCreated, group, err, http.StatusBadRequest)
}

func (h CategoryGroupHandler) Update(c *gin.Context) {
	var body model.CategoryGroup
	id, ok := pathUUID(c, "id", "Error while parsing id")
	if !ok || !bindJSON(c, &body) {
		return
	}
	answer(c, http.StatusOK, body, h.Service.Update(c.Request.Context(), id, body), http.StatusBadRequest)
}

func (h CategoryGroupHandler) DeleteById(c *gin.Context) {
	id, ok := pathUUID(c, "id", "Error while parsing id")
	if !ok {
		return
	}
	err := h.Service.DeleteById(c.Request.Context(), id)
	if errors.Is(err, repository.ErrInUse) {
		refuse(c, http.StatusConflict, "move or delete this group's categories first; system groups can't be deleted")
		return
	}
	answer(c, http.StatusOK, gin.H{"message": "deleted"}, err, http.StatusBadRequest)
}
