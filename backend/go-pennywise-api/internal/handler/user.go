package handler

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

type UserHandler struct{ Service service.UserService }

func (h UserHandler) Search(c *gin.Context) {
	users, err := h.Service.Search(c.Request.Context(), strings.TrimSpace(c.Query("email")))
	answer(c, http.StatusOK, users, err, http.StatusBadRequest)
}

func (h UserHandler) Update(c *gin.Context) {
	var user model.User
	if bindJSON(c, &user) {
		updated, err := h.Service.Update(c.Request.Context(), user)
		answer(c, http.StatusOK, updated, err, http.StatusBadRequest)
	}
}
