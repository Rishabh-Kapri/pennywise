package main

import (
	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/handler"
	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	sharedMiddleware "github.com/Rishabh-Kapri/pennywise/backend/shared/middleware"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

// pipelineRoutes serve mailboxes, the messages they bring and the jobs that read them.
func (a *app) pipelineRoutes(r routes) {
	jobs := service.NewJobs(service.JobDeps{
		Store:       a.jobs.Store,
		Broker:      a.jobs.Broker,
		Connections: a.db.MailConnection,
		Messages:    a.db.InboundMessage,
		Statements:  a.db.StatementImport,
		Uploads:     a.db.ReceiptUpload, Reads: a.db.ReceiptRead,
		Accounts:     a.db.Account,
		Categories:   a.db.Category,
		LLMModels:    a.db.UserLLMModel,
		RefetchGmail: service.NewGmailRefetch(a.ingest),
	})
	jobHandler := handler.JobHandler{Queries: jobs.Queries, Actions: jobs.Actions}
	reviewHandler := handler.ReviewHandler{Review: jobs.Review, Reruns: jobs.Reruns}
	inboundMessageHandler := handler.InboundMessageHandler{Service: service.NewInboundMessageService(a.db.InboundMessage)}
	jobScheduleHandler := handler.JobScheduleHandler{Service: service.NewJobScheduleService(a.jobs.Schedules, a.db.MailConnection)}
	mailConnectionHandler := handler.MailConnectionHandler{Service: service.NewMailConnectionService(a.ingest)}
	websocketHandler := handler.WebsocketHandler{Service: a.websocket}

	ws := r.budget("/ws")
	ws.GET("", r.read, websocketHandler.Connect)
	ws.GET("/sessions", r.read, websocketHandler.GetSessions)
	ws.POST("/test-event", r.write, websocketHandler.SendTestEvent)

	mailConnectionGroup := r.budget("/api/mail-connections", sharedMiddleware.RequireBudgetRole(sharedModel.BudgetRoleOwner, sharedModel.BudgetRoleEditor))
	mailConnectionGroup.GET("", r.read, mailConnectionHandler.List)
	mailConnectionGroup.POST("", r.write, mailConnectionHandler.Connect)
	mailConnectionGroup.PATCH("/:id", r.write, mailConnectionHandler.Update)
	mailConnectionGroup.DELETE("/:id", r.write, mailConnectionHandler.Disconnect)
	mailConnectionGroup.POST("/:id/sync", r.write, mailConnectionHandler.Sync)
	mailConnectionGroup.GET("/:id/backfill", r.read, mailConnectionHandler.BackfillCandidates)
	mailConnectionGroup.POST("/:id/backfill", r.write, mailConnectionHandler.Backfill)

	r.budget("/api/sync-status").GET("", r.read, handler.SyncStatus{Repo: a.db.SyncStatus}.Get)

	jobGroup := r.budget("/api/jobs", r.access.Load)
	jobGroup.GET("", r.read, jobHandler.List)
	jobGroup.GET("/schedules", r.read, jobScheduleHandler.List)
	jobGroup.GET("/:id", r.read, jobHandler.Get)
	jobGroup.POST("/retry-failed", r.write, jobHandler.RetryFailed)
	jobGroup.POST("/:id/run-again", r.write, jobHandler.RunAgain)
	jobGroup.POST("/:id/continue", r.write, jobHandler.Continue)
	jobGroup.POST("/:id/dismiss", r.write, jobHandler.Dismiss)
	jobGroup.POST("/:id/retry", r.write, jobHandler.Retry)
	jobGroup.POST("/:id/cancel", r.write, jobHandler.Cancel)

	messageGroup := r.budget("/api/messages", r.access.Load)
	messageGroup.GET("", r.read, inboundMessageHandler.List)
	messageGroup.POST("/rerun", r.write, reviewHandler.Rerun)
	messageGroup.POST("/:id/create", r.write, reviewHandler.CreateFromReview)
	messageGroup.POST("/:id/continue", r.write, reviewHandler.ContinueMessage)
	messageGroup.POST("/:id/same", r.write, reviewHandler.SamePayment)
	messageGroup.POST("/:id/dismiss", r.write, reviewHandler.DismissMessage)
}
