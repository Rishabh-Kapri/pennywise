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

type TagHandler struct{ Service service.TagService }

func (h TagHandler) List(c *gin.Context) {
	tags, err := h.Service.GetAll(c.Request.Context())
	answer(c, http.StatusOK, tags, err, http.StatusInternalServerError)
}

func (h TagHandler) Search(c *gin.Context) {
	tags, err := h.Service.Search(c.Request.Context(), strings.TrimSpace(c.Query("name")))
	answer(c, http.StatusOK, tags, err, http.StatusInternalServerError)
}

func (h TagHandler) Create(c *gin.Context) {
	var body model.Tag
	if !bindJSON(c, &body) {
		return
	}
	tag, err := h.Service.Create(c.Request.Context(), body)
	if errors.Is(err, service.ErrTagNameTaken) {
		fail(c, http.StatusConflict, err)
		return
	}
	answer(c, http.StatusCreated, tag, err, http.StatusBadRequest)
}

func (h TagHandler) Update(c *gin.Context) {
	var body model.Tag
	id, ok := pathUUID(c, "id", "Error while parsing id")
	if !ok || !bindJSON(c, &body) {
		return
	}
	err := h.Service.Update(c.Request.Context(), id, body)
	errorMap{cases: []errorCase{
		{service.ErrTagNameRequired, http.StatusBadRequest, ""},
		{service.ErrTagNameTaken, http.StatusConflict, ""},
		{repository.ErrNotFound, http.StatusNotFound, ""},
	}}.answer(c, http.StatusOK, gin.H{"message": "Tag updated"}, err)
}

func (h TagHandler) DeleteById(c *gin.Context) {
	id, ok := pathUUID(c, "id", "Error while parsing id")
	if !ok {
		return
	}
	err := h.Service.DeleteById(c.Request.Context(), id)
	answer(c, http.StatusOK, gin.H{"message": "Tag deleted"}, err, http.StatusInternalServerError)
}
