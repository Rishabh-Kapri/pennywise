package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

type PredictionHandler struct{ Service service.PredictionService }

func (h PredictionHandler) List(c *gin.Context) {
	ctx := c.Request.Context()
	predictions, err := h.Service.GetAll(ctx)
	for i := range predictions {
		service.PresentPrediction(ctx, &predictions[i], nil)
	}
	answer(c, http.StatusOK, predictions, err, http.StatusInternalServerError)
}

func (h PredictionHandler) ListCipherPredictions(c *gin.Context) {
	ctx := c.Request.Context()
	predictions, err := h.Service.GetAllCipherPredictions(ctx)
	if predictions == nil {
		predictions = []model.CipherPredictionRecord{}
	}
	for i := range predictions {
		service.PresentPrediction(ctx, nil, &predictions[i])
	}
	answer(c, http.StatusOK, predictions, err, http.StatusInternalServerError)
}

func (h PredictionHandler) GetByTransactionID(c *gin.Context) {
	ctx := c.Request.Context()
	id, ok := pathUUID(c, "transactionId", "Error while parsing transactionId")
	if !ok {
		return
	}
	details, err := h.Service.GetByTransactionID(ctx, id)
	if details != nil {
		service.PresentPrediction(ctx, details.Prediction, details.CipherPrediction)
	}
	answer(c, http.StatusOK, details, err, http.StatusInternalServerError)
}

func (h PredictionHandler) Create(c *gin.Context) {
	ctx := c.Request.Context()
	var body model.Prediction
	if !bindJSONOr(c, &body, http.StatusInternalServerError) {
		return
	}
	logger.Logger(ctx).Info("creating prediction")
	created, err := h.Service.Create(ctx, body)
	answer(c, http.StatusCreated, created, err, http.StatusBadRequest)
}

func (h PredictionHandler) Update(c *gin.Context) {
	var body model.Prediction
	id, ok := pathIDOr500(c)
	if !ok || !bindJSONOr(c, &body, http.StatusInternalServerError) {
		return
	}
	answer(c, http.StatusOK, body, h.Service.Update(c.Request.Context(), id, body), http.StatusBadRequest)
}

func (h PredictionHandler) DeleteById(c *gin.Context) {
	id, ok := pathIDOr500(c)
	if !ok {
		return
	}
	answer(c, http.StatusOK, nil, h.Service.DeleteById(c.Request.Context(), id), http.StatusInternalServerError)
}
