package handler

import (
	"net/http"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type PredictionHandler interface {
	List(c *gin.Context)
	ListCipherPredictions(c *gin.Context)
	GetByTransactionID(c *gin.Context)
	Create(c *gin.Context)
	Update(c *gin.Context)
	DeleteById(c *gin.Context)
}

type predictionHandler struct {
	service service.PredictionService
}

func NewPredictionHandler(service service.PredictionService) PredictionHandler {
	return &predictionHandler{service: service}
}

func (h *predictionHandler) List(c *gin.Context) {
	ctx := c.Request.Context()

	predictions, err := h.service.GetAll(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	for i := range predictions {
		service.PresentPrediction(ctx, &predictions[i], nil)
	}
	c.JSON(http.StatusOK, predictions)
}

func (h *predictionHandler) ListCipherPredictions(c *gin.Context) {
	ctx := c.Request.Context()

	predictions, err := h.service.GetAllCipherPredictions(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if predictions == nil {
		predictions = []model.CipherPredictionRecord{}
	}
	for i := range predictions {
		service.PresentPrediction(ctx, nil, &predictions[i])
	}
	c.JSON(http.StatusOK, predictions)
}

func (h *predictionHandler) GetByTransactionID(c *gin.Context) {
	ctx := c.Request.Context()

	id, ok := c.Params.Get("transactionId")
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "transactionId is needed"})
		return
	}
	parsedID, err := uuid.Parse(id)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Error while parsing transactionId"})
		return
	}

	details, err := h.service.GetByTransactionID(ctx, parsedID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if details != nil {
		service.PresentPrediction(ctx, details.Prediction, details.CipherPrediction)
	}
	c.JSON(http.StatusOK, details)
}

func (h *predictionHandler) Create(c *gin.Context) {
	ctx := c.Request.Context()

	var body model.Prediction
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	logger.Logger(ctx).Info("creating prediction")
	createdPredictions, err := h.service.Create(ctx, body)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, createdPredictions)
}

func (h *predictionHandler) Update(c *gin.Context) {
	ctx := c.Request.Context()
	id, ok := c.Params.Get("id")
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID is needed"})
		return
	}
	parsedId, err := uuid.Parse(id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error while parsing id"})
		return
	}

	var body model.Prediction
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	err = h.service.Update(ctx, parsedId, body) // update to parsedId if needed
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, body)
}

func (h *predictionHandler) DeleteById(c *gin.Context) {
	ctx := c.Request.Context()

	id, ok := c.Params.Get("id")
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID is needed"})
		return
	}
	parsedId, err := uuid.Parse(id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error while parsing id"})
	}
	err = h.service.DeleteById(ctx, parsedId)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, nil)
}
