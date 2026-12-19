package handler

import (
	"errors"
	"net/http"
	"strings"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type PayeeHandler interface {
	List(c *gin.Context)
	Search(c *gin.Context)
	GetById(c *gin.Context)
	GetRules(c *gin.Context)
	CreateRule(c *gin.Context)
	UpdateRule(c *gin.Context)
	DeleteRule(c *gin.Context)
	Create(c *gin.Context)
	Update(c *gin.Context)
	DeleteById(c *gin.Context)
	Stats(c *gin.Context)
	ListRules(c *gin.Context)
	Merge(c *gin.Context)
}

type payeeHandler struct {
	service service.PayeeService
}

func NewPayeeHandler(service service.PayeeService) PayeeHandler {
	return &payeeHandler{service: service}
}

func (h *payeeHandler) List(c *gin.Context) {
	ctx := c.Request.Context()
	payees, err := h.service.GetAll(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, payees)
}

func (h *payeeHandler) Search(c *gin.Context) {
	ctx := c.Request.Context()
	name := strings.TrimSpace(c.Query("name"))
	payees, err := h.service.Search(ctx, name)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, payees)
}

func (h *payeeHandler) Create(c *gin.Context) {
	ctx := c.Request.Context()
	var body model.Payee
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	createdPayee, err := h.service.Create(ctx, body)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, createdPayee)
}

func (h *payeeHandler) GetById(c *gin.Context) {
	ctx := c.Request.Context()
	id, ok := c.Params.Get("id")
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id is required"})
		return
	}
	parsedId, err := uuid.Parse(id)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Error while parsing id"})
		return
	}
	payee, err := h.service.GetById(ctx, parsedId)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error while getting payee"})
		return
	}
	c.JSON(http.StatusOK, payee)
}

func (h *payeeHandler) GetRules(c *gin.Context) {
	ctx := c.Request.Context()
	id, ok := c.Params.Get("id")
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id is required"})
		return
	}
	parsedId, err := uuid.Parse(id)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Error while parsing id"})
		return
	}
	rules, err := h.service.GetRules(ctx, parsedId)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error while getting payee rules"})
		return
	}
	c.JSON(http.StatusOK, rules)
}

func (h *payeeHandler) CreateRule(c *gin.Context) {
	ctx := c.Request.Context()
	id, ok := c.Params.Get("id")
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id is required"})
		return
	}
	parsedId, err := uuid.Parse(id)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Error while parsing id"})
		return
	}
	var body model.PayeeRule
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := h.service.CreateRule(ctx, parsedId, body); err != nil {
		status := payeeErrorStatus(err)
		if status == http.StatusInternalServerError {
			status = http.StatusBadRequest
		}
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"message": "Payee rule created"})
}

func (h *payeeHandler) UpdateRule(c *gin.Context) {
	ctx := c.Request.Context()
	id, ok := c.Params.Get("id")
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id is required"})
		return
	}
	ruleId, ok := c.Params.Get("ruleId")
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "rule id is required"})
		return
	}
	parsedId, err := uuid.Parse(id)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Error while parsing id"})
		return
	}
	parsedRuleId, err := uuid.Parse(ruleId)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Error while parsing rule id"})
		return
	}
	var body model.PayeeRule
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := h.service.UpdateRule(ctx, parsedId, parsedRuleId, body); err != nil {
		c.JSON(payeeErrorStatus(err), gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Payee rule updated"})
}

func (h *payeeHandler) DeleteRule(c *gin.Context) {
	ctx := c.Request.Context()
	ruleId, ok := c.Params.Get("ruleId")
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "rule id is required"})
		return
	}
	parsedRuleId, err := uuid.Parse(ruleId)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Error while parsing rule id"})
		return
	}
	if err := h.service.DeleteRule(ctx, parsedRuleId); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Payee rule deleted"})
}

func (h *payeeHandler) Update(c *gin.Context) {
	ctx := c.Request.Context()
	id, ok := c.Params.Get("id")
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID is needed"})
		return
	}
	parsedId, err := uuid.Parse(id)
	if err != nil {
		c.JSON(http.StatusInternalServerError,
			gin.H{"error": "Error while parsing id"})
		return
	}
	var body model.Payee
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	err = h.service.Update(ctx, parsedId, body)
	if err != nil {
		c.JSON(payeeErrorStatus(err), gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Payee updated"})
}

func (h *payeeHandler) DeleteById(c *gin.Context) {
	ctx := c.Request.Context()
	id, ok := c.Params.Get("id")
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID is needed"})
		return
	}
	parsedId, err := uuid.Parse(id)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	err = h.service.DeleteById(ctx, parsedId)
	if err != nil {
		c.JSON(payeeErrorStatus(err), gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Payee deleted"})
}

func (h *payeeHandler) Stats(c *gin.Context) {
	stats, err := h.service.GetStats(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, stats)
}

func (h *payeeHandler) ListRules(c *gin.Context) {
	rules, err := h.service.GetAllRules(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, rules)
}

func (h *payeeHandler) Merge(c *gin.Context) {
	var body model.PayeeMergeRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	result, err := h.service.Merge(c.Request.Context(), body)
	if err != nil {
		c.JSON(payeeErrorStatus(err), gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, result)
}

func payeeErrorStatus(err error) int {
	switch {
	case errors.Is(err, service.ErrPayeeNotFound):
		return http.StatusNotFound
	case errors.Is(err, service.ErrTransferPayee), errors.Is(err, service.ErrInvalidPayeeMerge),
		errors.Is(err, service.ErrPayeeNameRequired):
		return http.StatusBadRequest
	case errors.Is(err, service.ErrPayeeInUse):
		return http.StatusConflict
	default:
		return http.StatusInternalServerError
	}
}
