// Cipher reads bank messages into transactions (the job worker), serves the
// model calls go-pennywise-api asks for over HTTP, and runs the chat agent.
package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/agent/memory"
	agent "github.com/Rishabh-Kapri/pennywise/backend/cipher/agent/runtime"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/agent/tools"
	receiptAdapter "github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/adapters/receipt"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agentrun"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agenttools"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/config"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/factory"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/handler"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/llmusage"
	longterm "github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/memory"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/resolver"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/userllm"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/worker"
	"github.com/redis/go-redis/v9"
	"go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"

	sharedFactory "github.com/Rishabh-Kapri/pennywise/backend/shared/factory"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/httpclient"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	sharedMiddleware "github.com/Rishabh-Kapri/pennywise/backend/shared/middleware"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/otelSDK"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/transport"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/google/uuid"

	"github.com/gin-contrib/cors"
	"github.com/gin-contrib/gzip"
	"github.com/gin-gonic/gin"
)

const shutdownTimeout = 10 * time.Second

func healthPage(c *gin.Context) {
	c.String(http.StatusOK, "cipher Health OK!")
}

func main() {
	cfg := config.Load()
	logger.Setup(cfg.ServiceName)

	ctx, stop := signal.NotifyContext(utils.WithInternalAuthToken(
		utils.WithLocalService(context.Background(), "cipher"),
		cfg.InternalAuthToken,
	), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	log := logger.Logger(ctx)

	otelConfig := otelSDK.Load()
	tel, err := otelSDK.NewTelemetry(ctx, *otelConfig)
	if err != nil {
		logger.Fatal("error while otel setup", "error", err)
	}
	defer func() {
		if err := tel.Shutdown(ctx); err != nil {
			logger.Fatal("otel shutdown error", "error", err)
		}
	}()

	// The repository ports; DATABASE_DRIVER picks the adapter behind them.
	database, err := sharedFactory.ConnectDB(
		ctx,
		sharedFactory.Config{Driver: cfg.DatabaseDriver, URL: cfg.DatabaseURL},
	)
	if err != nil {
		logger.Fatal(err.Error())
	}
	defer database.Close()

	redisOptions := &redis.Options{Addr: "localhost:6379"}
	if cfg.RedisURL != "" {
		parsedOptions, err := redis.ParseURL(cfg.RedisURL)
		if err != nil {
			logger.Fatal("invalid redis url", "error", err)
		}
		redisOptions = parsedOptions
	}
	redisClient := redis.NewClient(redisOptions)
	defer redisClient.Close()

	pennywiseEngine := httpclient.NewHttpTransport(cfg.PennywiseServiceURL)
	pennywiseHttpTransport := transport.NewClient("pennywise", pennywiseEngine)

	// Service

	// Read-only pool for the agent's query tools. The built-in query tools bind
	// the budget as a parameter, so they are safe on any pool. execute_sql runs
	// SQL the model wrote, so it is registered only on a pool whose role
	// row-level security actually confines (tools.CheckAgentRole): without
	// AGENT_DB_URL, or with a role that fails the check, the agent has no
	// free-form SQL at all rather than SQL that can read every budget.
	agentReadDB := database.Pool
	agentSQLAllowed := false
	if cfg.AgentReadOnlyDatabaseURL != "" {
		agentReadDB, err = sharedFactory.OpenSQLPool(
			ctx,
			sharedFactory.Config{Driver: cfg.DatabaseDriver, URL: cfg.AgentReadOnlyDatabaseURL},
		)
		if err != nil {
			logger.Fatal("error connecting to agent read-only database", "error", err)
		}
		defer agentReadDB.Close()
		var appRole string
		if err := database.Pool.QueryRow(ctx, "SELECT current_user").Scan(&appRole); err != nil {
			logger.Fatal("error reading the application role", "error", err)
		}
		if err := tools.CheckAgentRole(ctx, agentReadDB, appRole); err != nil {
			logger.Logger(ctx).Error("AGENT_DB_URL role can't confine agent SQL: execute_sql is disabled", "error", err)
		} else {
			agentSQLAllowed = true
		}
	} else {
		logger.Logger(ctx).Warn(
			"AGENT_DB_URL is not set: execute_sql is disabled; the agent keeps its budget-scoped query tools",
		)
	}

	// Registration order is the order tools are sent to the provider, and it must
	// stay stable for prompt caching. Specific tools come before execute_sql so
	// the model sees the purpose-built options first.
	agentLocation := time.Local
	if cfg.AgentTimezone != "" {
		loaded, err := time.LoadLocation(cfg.AgentTimezone)
		if err != nil {
			logger.Fatal("invalid AGENT_TIMEZONE", "timezone", cfg.AgentTimezone, "error", err)
		}
		agentLocation = loaded
	}

	toolRegistry := tools.NewToolRegistry()
	toolRegistry.RegisterTool(tools.NewGetTodayTool(agentLocation))
	toolRegistry.RegisterTool(tools.NewGetBudgetInfoTool(agentReadDB))
	toolRegistry.RegisterTool(tools.NewGetSpendingSummaryTool(agentReadDB))
	toolRegistry.RegisterTool(tools.NewGetTopTransactionsTool(agentReadDB))
	toolRegistry.RegisterTool(tools.NewGetSchemaTool())
	if agentSQLAllowed {
		toolRegistry.RegisterTool(tools.NewExecuteSQLTool(agentReadDB))
	}
	toolRegistry.RegisterTool(tools.NewUpdateWorkingMemoryTool(database.AgentMemory))

	// Every chat model call (pipeline, statements, agent) runs on the budget
	// owner's own AI providers. There is no server-key fallback.
	llmCredentialsBox, err := utils.NewSecretBox(cfg.LLMCredentialsKey)
	if err != nil {
		logger.Logger(ctx).Warn("user AI provider keys can't be opened", "error", err)
		llmCredentialsBox = nil
	}
	// User URLs (Ollama, decision endpoints) are dialled through a client that
	// refuses private addresses.
	// Every model call made through these clients is recorded in llm_usage.
	usageRecorder := llmusage.NewStoreRecorder(database.LLMUsage)
	modelClients := resolver.NewResolver(
		llmCredentialsBox,
		transport.NewUserURLClient(cfg.AllowPrivateLLMURLs),
		tel,
		usageRecorder,
	)
	llmResolver := userllm.New(database.UserLLMModel, database.UserLLMProvider, modelClients)
	llmProviderHandler := handler.NewLLMProviderHandler(llmResolver)
	memoryService := memory.NewMemoryService(database.AgentMemory, llmResolver, agentLocation)

	longTermMemory := longterm.Service{
		Store: database.Memory, Txn: database.DBTxn,
		Embedder: longterm.OwnerEmbedder{Models: database.UserLLMModel, Clients: modelClients, Timeout: cfg.LLMCallTimeout},
	}
	merchants := longterm.Merchants{Service: longTermMemory}
	toolRegistry.RegisterTool(tools.NewFindPurchasesTool(longTermMemory, agentLocation))

	agent, err := agent.NewAgent(
		llmResolver,
		toolRegistry,
		agent.WithTelemetry(tel),
		agent.WithRedis(redisClient),
		agent.WithPennywiseAPI(pennywiseHttpTransport),
		agent.WithMemory(memoryService),
		agent.WithTitleModel(cfg.AgentTitleModel),
		agent.WithMaxTurns(cfg.AgentMaxTurns),
		agent.WithMaxToolCalls(cfg.AgentMaxToolCalls),
		agent.WithRunStore(database.Agent),
	)
	if err != nil {
		logger.Fatal("error while creating agent", "error", err)
	}

	predictionService := service.NewPredictionService(service.PredictionDeps{
		LLMResolver:    llmResolver,
		EmbeddingRepo:  database.TransactionEmbedding,
		AccountRepo:    database.Account,
		PayeeRepo:      database.Payee,
		PayeeRuleRepo:  database.PayeeRule,
		CategoryRepo:   database.Category,
		LLMModels:      database.UserLLMModel,
		Embedders:      modelClients,
		Tracer:         tel.Tracer,
		LLMCallTimeout: cfg.LLMCallTimeout,
	})

	agentService := agentrun.NewAgentService(agent, pennywiseHttpTransport, memoryService, llmResolver)

	// Handler
	predictionHandler := handler.NewPredictionHandler(predictionService)
	agentHandler := handler.NewAgentHandler(agentService)

	// Router
	router := gin.New()
	router.Use(gin.Recovery())
	router.Use(gzip.Gzip(gzip.DefaultCompression))
	router.Use(sharedMiddleware.StripInternalHeaders())
	router.Use(sharedMiddleware.RequestMetadata("cipher"))
	serviceAuth, err := sharedFactory.NewServiceAuthenticator(ctx, sharedFactory.ServiceAuthConfig{
		Tokens:   cfg.ServiceTokens,
		OwnToken: cfg.InternalAuthToken,
	})
	if err != nil {
		logger.Fatal("invalid SERVICE_TOKENS", "error", err)
	}
	router.Use(sharedMiddleware.InternalRequestAuth(cfg.InternalAuthToken, serviceAuth))
	router.Use(sharedMiddleware.InternalUserIDMiddleware())
	router.Use(sharedMiddleware.RequestLogger())
	router.Use(otelgin.Middleware(otelConfig.ServiceName))

	router.Use(cors.New(cors.Config{
		AllowOrigins: []string{"http://localhost:5173"},
		AllowMethods: []string{"GET", "POST"},
		AllowHeaders: []string{
			"Origin",
			"Content-Type",
			utils.HeaderInternalService,
			utils.HeaderInternalToken,
			utils.HeaderBudgetID,
			utils.HeaderCorrelationID,
			utils.HeaderCallerService,
			utils.HeaderOriginService,
		},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: false,
	}))

	{
		api := router.Group("/api")
		api.GET("", healthPage)

		// Connected agents sign in with a key of their own.
		api.Any("/mcp", handler.MCP{
			Keys: service.AgentKeys{Repo: database.AgentConnection, Members: database.BudgetMember},
			Tools: agenttools.New(agenttools.Deps{
				Data: database.AgentData, Sync: database.SyncStatus, Accounts: database.Account,
				Groups: database.CategoryGroup, Ready: database.Category, Transactions: database.Transaction,
			}),
		}.Handler())

		budgetApi := api.Group("")
		budgetApi.Use(sharedMiddleware.BudgetIdMiddleware(database.BudgetMember))
		budgetApi.POST("/email/extract", predictionHandler.ExtractEmailData)
		budgetApi.POST("/predict", predictionHandler.Predict)
		budgetApi.POST("/embeddings/transaction", predictionHandler.GenerateTransactionEmbedding)
		budgetApi.POST("/categories/describe", predictionHandler.SuggestCategoryDescription)
		budgetApi.POST("/statements/extract", predictionHandler.ExtractStatement)
		budgetApi.POST("/llm/models/test", llmProviderHandler.TestModel)

		learned := handler.Memory{Merchants: merchants}
		budgetApi.GET("/memory", learned.List)
		budgetApi.PUT("/memory/:id", learned.Correct)
		budgetApi.DELETE("/memory/:id", learned.Forget)
		budgetApi.GET("/memory/payments/:id", learned.Question)
		budgetApi.PUT("/memory/payments/:id", learned.Say)

		{
			agentApi := api.Group("/agent")
			agentApi.Use(sharedMiddleware.BudgetIdMiddleware(database.BudgetMember))
			agentApi.POST("/runs", agentHandler.CreateRun)
		}
	}

	addr := "0.0.0.0:" + cfg.Port
	log.Info("cipher listening on", "addr", addr)

	// setup server with graceful shutdown
	serverErr := make(chan error, 1)
	srv := &http.Server{
		Addr:    addr,
		Handler: router.Handler(),
	}
	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			serverErr <- err
			return
		}
	}()

	// setup worker
	var broker job.Broker // nil: no queue, so ingestion answers 503
	jobs, err := sharedFactory.ConnectJob(ctx, sharedFactory.JobConfig{
		Driver:    cfg.JobDriver,
		BrokerURL: cfg.JobBrokerURL,
		StoreURL:  cfg.JobStoreURL,
		RedisURL:  cfg.RedisURL,
	})
	if err != nil {
		logger.Fatal("connect job queue", "err", err)
	}
	var childJobs worker.ChildJobs // nil: a retried step decides again
	if jobs != nil {
		defer jobs.Close()
		broker = jobs.Broker
		if jobs.Store != nil {
			childJobs = jobs.Store
		}
	}

	statementImport, err := factory.NewStatementPipelineFactory(factory.StatementImportDeps{
		PipelineSteps:  database.PipelineStep,
		LLMModels:      database.UserLLMModel,
		Clients:        modelClients,
		LLMCallTimeout: cfg.LLMCallTimeout,
	})
	if err != nil {
		logger.Fatal("error building statement pipeline", "err", err)
	}
	receiptPipeline, err := factory.NewReceiptPipeline(factory.ReceiptPipelineDeps{
		PipelineSteps:  database.PipelineStep,
		LLMModels:      database.UserLLMModel,
		Clients:        modelClients,
		LLMCallTimeout: cfg.LLMCallTimeout,
	})
	if err != nil {
		logger.Fatal("error building receipt pipeline", "err", err)
	}
	messagePipeline, err := factory.NewMessagePipeline(factory.MessagePipelineDeps{
		PipelineSteps:  database.PipelineStep,
		LLMModels:      database.UserLLMModel,
		Categories:     database.Category,
		Aliases:        database.CounterpartyAlias,
		Merchants:      merchants,
		Sources:        database.TransactionSource,
		Clients:        modelClients,
		LLMCallTimeout: cfg.LLMCallTimeout,
	})
	if err != nil {
		logger.Fatal("error building message pipeline", "err", err)
	}

	workerErr := make(chan error, 1)
	workerDone := make(chan struct{})
	go func() {
		defer close(workerDone)
		err := worker.Setup(ctx, worker.WorkerDeps{
			Queues:   cfg.JobQueues,
			Broker:   broker,
			Pipeline: messagePipeline,

			ParkLowConfidence: cfg.MessageReviewPark,
			StatementImport:   statementImport,
			Merchants:         merchants,
			Receipts: worker.ReceiptDeps{
				Pipeline:   receiptPipeline,
				Pages:      receiptAdapter.Renderer{},
				Categories: database.Category,
				Reads:      database.ReceiptRead,
				File: func(ctx context.Context, transactionID, documentID uuid.UUID) ([]byte, error) {
					return transport.GetBytes(ctx, pennywiseHttpTransport,
						fmt.Sprintf("/api/transactions/%s/receipt/files/%s", transactionID, documentID))
				},
				Uploads: database.ReceiptUpload,
				UploadFile: func(ctx context.Context, id uuid.UUID) ([]byte, error) {
					return transport.GetBytes(ctx, pennywiseHttpTransport, fmt.Sprintf("/api/receipts/%s/file", id))
				},
				Broker: broker,
				Memory: longterm.Receipts{Memory: longTermMemory, Reads: database.ReceiptRead, Transactions: database.Transaction},
			},

			Bills: worker.BillDeps{
				Reader: receiptPipeline.Bill,
				Pages:  receiptAdapter.Renderer{},
				File: func(ctx context.Context, req model.MailFileRequest) ([]byte, error) {
					return transport.PostBytes(ctx, pennywiseHttpTransport, "/api/bills/email-file", req)
				},
			},
			StatementPasswords: database.StatementPassword,
			SecretBox:          llmCredentialsBox,
			AgentRuns:          database.Agent,
			Jobs:               childJobs,
		})
		if err != nil {
			workerErr <- err
			return
		}
	}()

	select {
	case <-ctx.Done():
		log.Info("server shutdown")
	case e := <-serverErr:
		if e != nil {
			log.Error("error starting server", "err", e)
		}
	case e := <-workerErr:
		if e != nil && !errors.Is(e, context.Canceled) {
			log.Error("unexpected worker error", "err", e)
		}
	}
	stop()

	// wait for a timeout for active connections to close
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Error("forced shutdown", "err", err)
	}

	select {
	case <-workerDone:
		log.Info("worker done")
	case <-shutdownCtx.Done():
		log.Info("worker didn't shutdown on time")
	}
}
