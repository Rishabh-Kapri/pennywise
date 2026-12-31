package main

import (
	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/handler"
	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	sharedFactory "github.com/Rishabh-Kapri/pennywise/backend/shared/factory"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
)

// aiRoutes serve the assistant, its models, and what the pipeline predicts.
func (a *app) aiRoutes(r routes) {
	agentHandler := handler.AgentHandler{
		Conversations: service.AgentConversations{Repo: a.db.Agent, Tx: a.db.DBTxn, Stops: sharedFactory.NewRunStops(a.redis)},
		Runs: service.AgentRuns{
			Client:    service.NewCipherAgentClient(a.cipher),
			Repo:      a.db.Agent,
			Tx:        a.db.DBTxn,
			Models:    a.db.UserLLMModel,
			Stops:     sharedFactory.NewRunStops(a.redis),
			Websocket: a.websocket,
		},
	}
	aiProviderHandler := handler.AIProviderHandler{Service: service.NewAIProviderService(
		a.db.UserLLMProvider, a.credentials, a.isDemoUser,
	)}
	aiModelHandler := handler.AIModelHandler{
		Service: service.NewAIModelService(a.db.UserLLMModel, service.NewCipherModelTester(a.cipher), a.isDemoUser),
		Picker: service.AIModelPicker{
			Repo: a.db.UserLLMModel, Listed: service.NewCipherModelLister(a.cipher), IsDemoUser: a.isDemoUser,
		},
	}
	aiUsageHandler := handler.AIUsageHandler{Service: service.NewAIUsageService(a.db.LLMUsage)}
	embeddingHandler := handler.EmbeddingHandler{Service: service.NewEmbeddingService(a.db.Embedding)}
	predictionHandler := handler.PredictionHandler{Service: a.predictions}
	predictionReviewHandler := handler.PredictionReviewHandler{Service: service.NewPredictionReviewService(
		a.db.PredictionReview,
		a.db.Transaction,
		a.transactions.Writer,
		a.transactions.Feedback,
	)}
	learningHandler := handler.LearningHandler{Service: a.transactions.Backfill}
	pipelineStepHandler := handler.PipelineStepHandler{
		Service: service.NewPipelineStepService(a.pipelines, a.db.PipelineStep, a.db.UserLLMModel),
	}

	connections := handler.AgentConnections{Service: service.AgentConnections{Repo: a.db.AgentConnection}}
	agents := r.budget("/api/agent-connections")
	agents.GET("", r.read, connections.List)
	agents.POST("", r.admin, connections.Create)
	agents.PUT("/:id", r.admin, connections.Update)
	// A viewer must still be able to revoke their own connection.
	r.user("/api/agent-connections").DELETE("/:id", r.admin, connections.Revoke)
	// Cipher verifies connected agents using their own keys.
	proxy, err := handler.AgentProxy{Cipher: a.config.CipherServiceURL, Limit: service.NewRateLimitService(a.redis)}.Handler()
	if err != nil {
		logger.Fatal("invalid CIPHER_SERVICE_URL", "error", err)
	}
	r.engine.Any("/api/mcp", proxy)

	learned, err := handler.MemoryProxy(a.config.CipherServiceURL, a.config.InternalAuthToken)
	if err != nil {
		logger.Fatal("invalid CIPHER_SERVICE_URL", "error", err)
	}
	memoryGroup := r.budget("/api/memory")
	memoryGroup.GET("", r.read, learned)
	memoryGroup.PUT("/:id", r.write, learned)
	memoryGroup.DELETE("/:id", r.write, learned)
	memoryGroup.GET("/payments/:id", r.read, learned)
	memoryGroup.PUT("/payments/:id", r.write, learned)
	// It changes nothing, but runs the owner's models.
	memoryGroup.POST("/try", r.write, learned)

	agentGroup := r.budget("/api/agent")
	agentGroup.GET("/models", r.read, agentHandler.ChatModels)
	agentGroup.GET("/conversations", r.read, agentHandler.GetConversations)
	agentGroup.GET("/conversations/:id/messages", r.read, agentHandler.GetConversationMessages)
	agentGroup.GET("/conversations/:id/usage", r.read, agentHandler.ConversationUsage)
	agentGroup.PATCH("/conversations/:conversationId", r.write, agentHandler.UpdateConversation)
	agentGroup.DELETE("/conversations/:conversationId", r.write, agentHandler.DeleteConversation)
	agentGroup.PATCH("/conversations/:conversationId/message/:messageId", r.write, agentHandler.UpdateConversationMessageContent)
	agentGroup.POST("/runs", r.write, agentHandler.CreateRun)
	agentGroup.GET("/runs/:id", r.read, agentHandler.GetRun)
	agentGroup.POST("/runs/:id/cancel", r.write, agentHandler.CancelRun)
	agentGroup.PATCH("/:entity/:id/metadata", r.write, agentHandler.UpdateEntityMetadata)

	// Providers belong to the user; the budget header is only needed
	// because cipher resolves a test call through the budget owner.
	// Owner only: a shared budget runs on its owner's keys, and cipher's
	// test call resolves through the owner.
	aiProviderGroup := r.budget("/api/ai-providers", r.ownerOnly)
	aiProviderGroup.GET("", r.read, aiProviderHandler.List)
	aiProviderGroup.PUT("/:provider", r.write, aiProviderHandler.Upsert)
	aiProviderGroup.PUT("/:provider/privacy", r.write, aiProviderHandler.SetPrivacy)
	aiProviderGroup.GET("/:provider/models", r.read, aiModelHandler.Listed)
	aiProviderGroup.DELETE("/:provider", r.del, aiProviderHandler.Delete)

	// Models run with those keys. Each is tested (through cipher) before
	// it's saved or changed. Like keys, they belong to the user; the budget
	// header is only for cipher's test call.
	aiModelGroup := r.budget("/api/ai-models", r.ownerOnly)
	aiModelGroup.GET("", r.read, aiModelHandler.List)
	aiModelGroup.POST("", r.write, aiModelHandler.Create)
	aiModelGroup.POST("/listed", r.write, aiModelHandler.AddListed)
	aiModelGroup.PUT("/order", r.write, aiModelHandler.Reorder)
	aiModelGroup.PUT("/:id", r.write, aiModelHandler.Update)
	aiModelGroup.PUT("/:id/enabled", r.write, aiModelHandler.SetEnabled)
	aiModelGroup.PUT("/:id/pricing", r.write, aiModelHandler.SetPricing)
	aiModelGroup.PUT("/:id/limits", r.write, aiModelHandler.SetLimits)
	aiModelGroup.PUT("/:id/privacy", r.write, aiModelHandler.SetPrivacy)
	aiModelGroup.POST("/:id/default", r.write, aiModelHandler.SetDefault)
	aiModelGroup.POST("/:id/test", r.write, aiModelHandler.Test)
	aiModelGroup.DELETE("/:id", r.del, aiModelHandler.Delete)

	// What the budget's model calls used and cost. Owner only: they run
	// on the owner's keys.
	r.budget("/api/ai-usage", r.ownerOnly).GET("", r.read, aiUsageHandler.Summary)

	predictionGroup := r.budget("/api/predictions", r.access.Load)
	predictionGroup.GET("", r.read, predictionHandler.List)
	predictionGroup.GET("/cipher", r.read, predictionHandler.ListCipherPredictions)
	predictionGroup.GET("/transactions/:transactionId", r.read, predictionHandler.GetByTransactionID)
	predictionGroup.GET("/review", r.read, predictionReviewHandler.Queue)
	predictionGroup.POST("/review/:id", r.write, predictionReviewHandler.Review)
	predictionGroup.GET("/learning", r.read, learningHandler.Status)
	predictionGroup.POST("/learning/backfill", r.write, learningHandler.Backfill)
	predictionGroup.POST("", r.write, predictionHandler.Create)
	predictionGroup.PATCH(":id", r.write, predictionHandler.Update)
	predictionGroup.DELETE(":id", r.del, predictionHandler.DeleteById)

	embeddingGroup := r.user("/api/embeddings")
	embeddingGroup.POST("", r.write, embeddingHandler.Create)
	embeddingGroup.GET("/search", r.read, embeddingHandler.Search)

	// The budget's pipeline settings: every system pipeline (shared/pipeline)
	// with the budget's step overrides applied.
	pipelinesGroup := r.budget("/api/pipelines")
	pipelinesGroup.GET("", r.read, pipelineStepHandler.List)
	pipelinesGroup.PUT("/:pipeline/steps/:step", r.write, pipelineStepHandler.Update)
	pipelinesGroup.DELETE("/:pipeline/steps/:step", r.del, pipelineStepHandler.Reset)
}
