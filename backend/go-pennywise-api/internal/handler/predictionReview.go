package handler

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

type PredictionReviewHandler struct {
	Service *service.PredictionReviewService
}

func (h PredictionReviewHandler) Queue(c *gin.Context) {
	ctx := c.Request.Context()
	limit := 0
	if raw := c.Query("limit"); raw != "" {
		var err error
		if limit, err = strconv.Atoi(raw); err != nil || limit < 1 {
			refuse(c, http.StatusBadRequest, "invalid limit")
			return
		}
	}
	items, err := h.Service.GetQueue(ctx, c.Query("includeReviewed") == "true", limit)
	for i := range items {
		service.PresentPrediction(ctx, nil, &items[i].CipherPredictionRecord)
	}
	answer(c, http.StatusOK, items, err, http.StatusInternalServerError)
}

func (h PredictionReviewHandler) Review(c *gin.Context) {
	ctx := c.Request.Context()
	var body model.PredictionReviewRequest
	id, ok := pathID(c, "id")
	if !ok || !bindJSON(c, &body) {
		return
	}
	item, err := h.Service.Review(ctx, id, body)
	if errors.Is(err, repository.ErrNotFound) {
		refuse(c, http.StatusNotFound, "prediction not found")
		return
	}
	if item != nil {
		service.PresentPrediction(ctx, nil, &item.CipherPredictionRecord)
	}
	answer(c, http.StatusOK, item, err, http.StatusBadRequest)
}
