package handler

import (
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

type HouseholdHandler struct{ Service *service.HouseholdService }

func (h HouseholdHandler) Get(c *gin.Context) {
	var id *uuid.UUID
	if c.Param("id") != "" {
		transaction, ok := pathUUID(c, "id", "")
		if !ok {
			return
		}
		id = &transaction
	}
	data, err := h.Service.Get(c.Request.Context(), id)
	auditResponse(c, data, err)
}

func (h HouseholdHandler) Add(c *gin.Context) {
	var body struct {
		Name string `json:"name"`
	}
	if bindJSONAs(c, &body, "") {
		auditResponse(c, gin.H{}, h.Service.AddPerson(c.Request.Context(), body.Name))
	}
}

func (h HouseholdHandler) Owners(c *gin.Context) {
	var body struct {
		Accounts []model.Ownership `json:"accounts"`
		Confirm  bool              `json:"confirmBackfill"`
	}
	if bindJSONAs(c, &body, "") {
		auditResponse(c, gin.H{}, h.Service.Owners(c.Request.Context(), body.Accounts, body.Confirm))
	}
}

func (h HouseholdHandler) Attribute(c *gin.Context) {
	var body model.Attribution
	if id, ok := pathUUID(c, "id", ""); ok && bindJSONAs(c, &body, "") {
		auditResponse(c, gin.H{"version": body.Version + 1}, h.Service.Attribute(c.Request.Context(), id, body))
	}
}

func (h HouseholdHandler) Link(c *gin.Context) {
	var body struct {
		UserID     uuid.UUID `json:"userId"`
		PersonID   uuid.UUID `json:"personId"`
		PreviousID uuid.UUID `json:"previousId"`
	}
	if bindJSONAs(c, &body, "") {
		auditResponse(c, gin.H{}, h.Service.Link(c.Request.Context(), body.UserID, body.PersonID, body.PreviousID))
	}
}
