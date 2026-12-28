package handler

import (
	"cmp"
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

type EmbeddingHandler struct{ Service service.EmbeddingService }

func (h EmbeddingHandler) Search(c *gin.Context) {
	limit, err := strconv.ParseInt(cmp.Or(c.Query("limit"), "5"), 10, 64)
	if err != nil {
		fail(c, http.StatusBadRequest, err)
		return
	}
	docType := cmp.Or(strings.TrimSpace(c.Query("type")), "journal_bullet")
	docs, err := h.Service.Get(context.Background(), docType, strings.TrimSpace(c.Query("query")), limit)
	answer(c, http.StatusOK, docs, err, http.StatusBadRequest)
}

func (h EmbeddingHandler) Create(c *gin.Context) {
	var body model.Embedding
	if bindJSON(c, &body) {
		err := h.Service.Create(context.Background(), body)
		answer(c, http.StatusOK, gin.H{"message": "Embedding Created!"}, err, http.StatusBadRequest)
	}
}
