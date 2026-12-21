package handler

import (
	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type HouseholdHandler struct{ s *service.HouseholdService }

func NewHouseholdHandler(s *service.HouseholdService) *HouseholdHandler { return &HouseholdHandler{s} }

func (h *HouseholdHandler) Get(c *gin.Context) {
	var id *uuid.UUID
	if raw := c.Param("id"); raw != "" {
		v, err := uuid.Parse(raw)
		if err != nil {
			c.Status(400)
			return
		}
		id = &v
	}
	data, err := h.s.Get(c.Request.Context(), id)
	auditResponse(c, data, err)
}

func (h *HouseholdHandler) Add(c *gin.Context) {
	var body struct {
		Name string `json:"name"`
	}
	if c.ShouldBindJSON(&body) != nil {
		c.Status(400)
		return
	}
	auditResponse(c, gin.H{}, h.s.AddPerson(c.Request.Context(), body.Name))
}

func (h *HouseholdHandler) Owners(c *gin.Context) {
	var body struct {
		Accounts []model.Ownership `json:"accounts"`
		Confirm  bool              `json:"confirmBackfill"`
	}
	if c.ShouldBindJSON(&body) != nil {
		c.Status(400)
		return
	}
	auditResponse(c, gin.H{}, h.s.Owners(c.Request.Context(), body.Accounts, body.Confirm))
}

func (h *HouseholdHandler) Attribute(c *gin.Context) {
	var body model.Attribution
	id, err := uuid.Parse(c.Param("id"))
	if err != nil || c.ShouldBindJSON(&body) != nil {
		c.Status(400)
		return
	}
	auditResponse(c, gin.H{"version": body.Version + 1}, h.s.Attribute(c.Request.Context(), id, body))
}

func (h *HouseholdHandler) Link(c *gin.Context) {
	var body struct {
		UserID     uuid.UUID `json:"userId"`
		PersonID   uuid.UUID `json:"personId"`
		PreviousID uuid.UUID `json:"previousId"`
	}
	if c.ShouldBindJSON(&body) != nil {
		c.Status(400)
		return
	}
	auditResponse(c, gin.H{}, h.s.Link(c.Request.Context(), body.UserID, body.PersonID, body.PreviousID))
}
