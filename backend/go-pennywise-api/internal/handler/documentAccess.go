package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
)

type DocumentAccess struct{ Policy *service.DocumentAccessPolicy }

func (h DocumentAccess) Load(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	ctx, err := h.Policy.Load(c.Request.Context())
	if err != nil {
		c.AbortWithStatus(http.StatusInternalServerError)
		return
	}
	c.Request = c.Request.WithContext(ctx)
	c.Next()
}
func (h DocumentAccess) Preference(c *gin.Context) {
	var connection *uuid.UUID
	if raw, ok := c.GetQuery("connectionId"); ok {
		id, err := uuid.Parse(raw)
		if err != nil {
			c.Status(400)
			return
		}
		connection = &id
	}
	var body struct {
		Shared *bool `json:"shared"`
	}
	if c.Request.Method == http.MethodPut && (c.ShouldBindJSON(&body) != nil || body.Shared == nil) {
		c.Status(400)
		return
	}
	kind := c.Query("kind")
	if kind != "" && (kind != "sms" || connection != nil) {
		c.Status(400)
		return
	}
	shared, err := h.Policy.Preference(c.Request.Context(), connection, kind == "sms", body.Shared)
	auditResponse(c, gin.H{"shared": shared}, err)
}
