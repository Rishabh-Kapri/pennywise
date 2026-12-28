// Package handler is ingest's HTTP side: it turns requests into
// ports.InboundMessage and hands them to the ingest service.
package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Rishabh-Kapri/pennywise/backend/ingest/internal/service"
	sharedMiddleware "github.com/Rishabh-Kapri/pennywise/backend/shared/middleware"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// Deps are the use cases behind /api/ingest.
type Deps struct {
	Ingest      service.IngestService
	Connections Connections
	Syncs       SyncRequester
	Backfills   Backfiller
	Refetch     Refetcher
}

// Register adds the /api/ingest routes, each with the API key scope it needs.
// Every route writes to or reads the budget in X-Budget-ID, which the caller's
// middleware has already checked.
func Register(r gin.IRoutes, deps Deps) {
	messages := messageHandler{deps.Ingest}
	connections := connectionHandler{deps.Connections}
	syncs := syncHandler{deps.Syncs}
	backfills := backfillHandler{deps.Backfills}
	refetch := refetchHandler{deps.Refetch}

	read := sharedMiddleware.RequireScopes(model.ScopeRead)
	write := sharedMiddleware.RequireScopes(model.ScopeWrite)
	r.POST("/messages", write, messages.Ingest)
	r.POST("/sms", write, sharedMiddleware.RequireBudgetRole(model.BudgetRoleOwner, model.BudgetRoleEditor), messages.Sms)
	roleCheck := sharedMiddleware.RequireBudgetRole(model.BudgetRoleOwner, model.BudgetRoleEditor)
	manager := func(c *gin.Context) {
		if _, err := utils.UserIDFromContext(c.Request.Context()); err != nil {
			c.AbortWithStatus(http.StatusForbidden)
			return
		}
		roleCheck(c)
	}
	r.GET("/connections", read, manager, connections.List)
	r.POST("/connections", write, manager, connections.Connect)
	r.PATCH("/connections/:id", write, manager, connections.Update)
	r.DELETE("/connections/:id", write, manager, connections.Disconnect)
	r.POST("/connections/:id/sync", write, manager, syncs.SyncNow)
	r.GET("/connections/:id/backfill", read, manager, backfills.Candidates)
	r.POST("/connections/:id/backfill", write, manager, backfills.Queue)
	r.POST("/gmail/refetch", write, refetch.Gmail)
	r.POST("/gmail/file", write, refetch.GmailFile)
	r.POST("/test", write, manager, syncs.Test)
}
