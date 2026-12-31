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

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	receiptAdapter "github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/adapters/receipt"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/conversation"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/run"
	agent "github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/runtime"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/tools"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/config"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/factory"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/handler"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/llmusage"
	longterm "github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/memory"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/resolver"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/userllm"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/worker"
	sharedFactory "github.com/Rishabh-Kapri/pennywise/backend/shared/factory"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/httpclient"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	sharedMiddleware "github.com/Rishabh-Kapri/pennywise/backend/shared/middleware"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/otelSDK"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/transport"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

const shutdownTimeout = 10 * time.Second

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

	// Services

	agentLocation := time.Local
	if cfg.AgentTimezone != "" {
		loaded, err := time.LoadLocation(cfg.AgentTimezone)
		if err != nil {
			logger.Fatal("invalid AGENT_TIMEZONE", "timezone", cfg.AgentTimezone, "error", err)
		}
		agentLocation = loaded
	}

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
	chatEvents := agent.NewChatEvents(redisClient)

	ownerEmbedder := longterm.OwnerEmbedder{Models: database.UserLLMModel, Clients: modelClients, Timeout: cfg.LLMCallTimeout}
	longTermMemory := longterm.Service{Store: database.Memory, Txn: database.DBTxn, Embedder: ownerEmbedder}
	merchants := longterm.Merchants{Service: longTermMemory}

	// The chat and connected agents answer from the same tools.
	budgetTools := tools.NewBudgetTools(tools.BudgetDeps{
		Data: database.AgentData, Sync: database.SyncStatus, Accounts: database.Account,
		Groups: database.CategoryGroup, Ready: database.Category, Transactions: database.Transaction,
		Sources: database.TransactionSource, API: tools.API{Client: pennywiseHttpTransport},
	})

	chatAgent := agent.NewAgent(agent.Config{
		LLMResolver: llmResolver,
		Tools:       agentTools(budgetTools, agentLocation, longTermMemory, database.ReceiptRead),
		Telemetry:   tel,
		Events:      chatEvents,
		Saver: agent.RunSaver{
			PennywiseAPI: pennywiseHttpTransport,
			RunStore:     database.Agent,
			// No Observer: chat observations are off until they are reworked.
		},
		Names:        budgetTools.NamesInBudget,
		MaxTurns:     cfg.AgentMaxTurns,
		MaxToolCalls: cfg.AgentMaxToolCalls,
	})

	// The model calls go-pennywise-api asks for.
	chain := &service.ModelChain{Resolver: llmResolver, CallTimeout: cfg.LLMCallTimeout}
	budgetEmbedder := &service.BudgetEmbedder{
		Models: database.UserLLMModel, Clients: modelClients, CallTimeout: cfg.LLMCallTimeout,
	}
	emailExtractor := &service.EmailExtractor{Chain: chain, Tracer: tel.Tracer}
	transactionEmbedder := &service.TransactionEmbedder{Emails: emailExtractor, Embedder: budgetEmbedder}

	agentService := run.NewAgentService(chatAgent, conversation.NewContextBuilder(database.AgentMemory), run.Titles{
		LLMResolver:  llmResolver,
		PennywiseAPI: pennywiseHttpTransport,
		Events:       chatEvents,
	}, database.Agent, sharedFactory.NewRunStops(redisClient))

	pipelineDeps := factory.Deps{
		PipelineSteps:  database.PipelineStep,
		LLMModels:      database.UserLLMModel,
		Categories:     database.Category,
		Aliases:        database.CounterpartyAlias,
		Merchants:      merchants,
		Sources:        database.TransactionSource,
		Clients:        modelClients,
		LLMCallTimeout: cfg.LLMCallTimeout,
	}
	statementImport, err := factory.NewStatementPipelineFactory(pipelineDeps)
	if err != nil {
		logger.Fatal("error building statement pipeline", "err", err)
	}
	receiptPipeline, err := factory.NewReceiptPipeline(pipelineDeps)
	if err != nil {
		logger.Fatal("error building receipt pipeline", "err", err)
	}
	messagePipeline, err := factory.NewMessagePipeline(pipelineDeps)
	if err != nil {
		logger.Fatal("error building message pipeline", "err", err)
	}

	agentHandler := handler.NewAgentHandler(agentService)

	serviceAuth, err := sharedFactory.NewServiceAuthenticator(ctx, sharedFactory.ServiceAuthConfig{
		Tokens:   cfg.ServiceTokens,
		OwnToken: cfg.InternalAuthToken,
	})
	if err != nil {
		logger.Fatal("invalid SERVICE_TOKENS", "error", err)
	}
	router := newRouter(cfg.InternalAuthToken, otelConfig.ServiceName, serviceAuth)
	{
		api := router.Group("/api")
		api.GET("", healthPage)

		// Connected agents sign in with a key of their own.
		api.Any("/mcp", handler.MCP{
			Keys:  service.AgentKeys{Repo: database.AgentConnection, Members: database.BudgetMember},
			Tools: budgetTools,
		}.Handler())

		budgetApi := api.Group("")
		budgetApi.Use(sharedMiddleware.BudgetIdMiddleware(database.BudgetMember))
		budgetApi.POST("/embeddings/transaction", handler.GenerateTransactionEmbedding(transactionEmbedder))
		budgetApi.POST("/categories/describe", handler.SuggestCategoryDescription(service.CategoryDescriber{Chain: chain}))
		budgetApi.POST("/statements/extract", handler.ExtractStatement(service.StatementExtractor{Chain: chain}))
		budgetApi.POST("/llm/models/test", llmProviderHandler.TestModel)
		budgetApi.GET("/llm/providers/:provider/models", llmProviderHandler.ListModels)

		learned := handler.Memory{Merchants: merchants}
		budgetApi.GET("/memory", learned.List)
		budgetApi.PUT("/memory/:id", learned.Correct)
		budgetApi.DELETE("/memory/:id", learned.Forget)
		budgetApi.GET("/memory/payments/:id", learned.Question)
		budgetApi.PUT("/memory/payments/:id", learned.Say)
		// Its memory can't be changed, and its steps have no job queue.
		tried := &handler.Try{Deps: worker.TryDeps{
			Messages: worker.MessageDeps{Pipeline: messagePipeline, ParkLowConfidence: cfg.MessageReviewPark},
			Statements: worker.StatementDeps{
				Import:    statementImport,
				Passwords: worker.StatementPasswords{Repo: database.StatementPassword, Box: llmCredentialsBox},
			},
			Receipts: worker.ReceiptDeps{Pipeline: receiptPipeline, Pages: receiptAdapter.Renderer{}, Categories: database.Category},
			Memory: longterm.Merchants{Service: longterm.Service{
				Store: longterm.ReadOnly(database.Memory), Embedder: ownerEmbedder,
			}},
			Transactions: database.Transaction,
			Tags:         database.Tag,
			EmbedWith:    ownerEmbedder.EmbedWith,
			Models:       database.UserLLMModel,
		}}
		budgetApi.POST("/memory/try", tried.Run)

		{
			agentApi := api.Group("/agent")
			agentApi.Use(sharedMiddleware.BudgetIdMiddleware(database.BudgetMember))
			agentApi.POST("/runs", agentHandler.CreateRun)
			agentApi.POST("/runs/:id/cancel", agentHandler.CancelRun)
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

	workerErr := make(chan error, 1)
	workerDone := make(chan struct{})
	go func() {
		defer close(workerDone)
		err := worker.Setup(ctx, worker.WorkerDeps{
			Queues:    cfg.JobQueues,
			Broker:    broker,
			Telemetry: tel,
			Messages: worker.MessageDeps{
				Broker:            broker,
				Pipeline:          messagePipeline,
				StatementSteps:    statementImport,
				ParkLowConfidence: cfg.MessageReviewPark,
			},
			Statements: worker.StatementDeps{
				Broker: broker,
				Import: statementImport,
				Passwords: worker.StatementPasswords{
					Repo: database.StatementPassword,
					Box:  llmCredentialsBox,
				},
			},
			Merchants: merchants,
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
			AgentRuns: database.Agent,
			Jobs:      childJobs,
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
