package main

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/factory"

	apiClient "github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/client"
	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/config"
	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/handler"
	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/middleware"
	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/storage"
	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/websocket"
	jobWorker "github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/worker"
	"go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/httpclient"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	sharedMiddleware "github.com/Rishabh-Kapri/pennywise/backend/shared/middleware"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/otelSDK"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/pipeline"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/transport"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"

	"github.com/gin-contrib/cors"
	"github.com/gin-contrib/gzip"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

// workerShutdownTimeout is a little over the job worker's own 30s, so it can
// report its result first.
const workerShutdownTimeout = 35 * time.Second

// traceRequest leaves out the health check (polled by the platform) and the
// websocket, whose span would last as long as the connection.
func traceRequest(c *gin.Context) bool {
	switch c.FullPath() {
	case "/api", "/ws":
		return false
	}
	return true
}

func healthPage(c *gin.Context) {
	c.String(http.StatusOK, "Health OK!")
}

func main() {
	config := config.Load()
	logger.Setup(config.ServiceName)
	if err := configurePreview(&config); err != nil {
		logger.Fatal("preview configuration", "error", err)
	}
	ctx := utils.WithInternalAuthToken(
		utils.WithLocalService(context.Background(), config.ServiceName),
		config.InternalAuthToken,
	)
	appCtx, cancel := context.WithCancel(ctx)
	defer cancel()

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
	database, err := factory.ConnectDB(ctx, factory.Config{Driver: config.DatabaseDriver, URL: config.DatabaseURL})
	if err != nil {
		logger.Fatal("error opening database", "error", err)
	}
	defer database.Close()
	logger.Logger(ctx).Info("connected to database")

	redisOptions := &redis.Options{Addr: "localhost:6379"}
	if config.RedisURL != "" {
		parsedOptions, err := redis.ParseURL(config.RedisURL)
		if err != nil {
			logger.Logger(ctx).Error("invalid redis url", "error", err)
			panic(err)
		}
		redisOptions = parsedOptions
	}
	redisClient := redis.NewClient(redisOptions)
	defer redisClient.Close()

	router := gin.New()
	// Client label is a display hint only. Identity comes from authentication.
	router.Use(func(c *gin.Context) {
		if source := c.GetHeader("X-Pennywise-Client"); source == "WEB" || source == "ANDROID" {
			c.Request = c.Request.WithContext(service.WithAuditSource(c.Request.Context(), source))
		}
		c.Next()
	})
	// The request span comes first so its duration covers every middleware
	// (auth, membership check, ETag hashing, gzip), and a recovered panic
	// still shows as a 500 on it. ServerTiming adds the database time.
	router.Use(otelgin.Middleware(otelConfig.ServiceName, otelgin.WithGinFilter(traceRequest)))
	router.Use(sharedMiddleware.ServerTiming())
	router.Use(gin.Recovery())
	router.Use(gzip.Gzip(gzip.DefaultCompression))
	router.Use(sharedMiddleware.StripInternalHeaders())
	router.Use(sharedMiddleware.RequestMetadata(config.ServiceName))
	serviceAuth, err := factory.NewServiceAuthenticator(ctx, factory.ServiceAuthConfig{
		Tokens:   config.ServiceTokens,
		OwnToken: config.InternalAuthToken,
	})
	if err != nil {
		logger.Fatal("invalid SERVICE_TOKENS", "error", err)
	}
	router.Use(sharedMiddleware.InternalRequestAuth(config.InternalAuthToken, serviceAuth))
	router.Use(sharedMiddleware.RequestLogger())
	router.Use(sharedMiddleware.ETagMiddleware())

	allowedOrigins := []string{
		"http://localhost:5000",
		"http://localhost:5173",
		"http://localhost:5100",
		"https://pennywise-fe-production.up.railway.app",
		"https://react-fe-production-8fe5.up.railway.app",
		"https://dev.pennywise.cloud",
		"https://pennywise.cloud",
		"https://www.pennywise.cloud",
		"https://pennywise.nastydomain.space",
		"https://react-fe-dev.up.railway.app",
	}
	if config.PrivatePreview {
		allowedOrigins = []string{"https://" + config.Domain}
		router.Use(privatePreviewGate(config.PreviewPassword))
	}
	router.Use(cors.New(cors.Config{
		AllowOrigins: allowedOrigins,
		AllowMethods: []string{"GET", "POST", "PATCH", "PUT", "DELETE"},
		AllowHeaders: []string{"X-Pennywise-Client",
			"Origin",
			"Content-Type",
			"Authorization",
			"If-Match",
			utils.HeaderAPIKey,
			utils.HeaderBudgetID,
			utils.HeaderCorrelationID,
			utils.HeaderCallerService,
			utils.HeaderOriginService,
			utils.HeaderInternalToken,
			utils.HeaderInternalService,
		},
		ExposeHeaders:    []string{"Content-Length", "ETag", "Server-Timing"},
		AllowCredentials: true,
		// Every call carries Authorization, so the browser asks permission first.
		// Without this it remembers the answer for 5 seconds; browsers cap it
		// lower than this (Chrome at 2 hours).
		MaxAge: 12 * time.Hour,
	}))

	budgetService := service.NewBudgetService(
		database.Budget,
		database.BudgetMember,
		database.Payee,
		database.Category,
		database.CategoryGroup,
		database.DBTxn,
	)
	budgetHandler := handler.NewBudgetHandler(budgetService)

	bills := service.Bills{Repo: database.Bills, Rules: database.RecurringTransaction, Audit: database.AuditedTxn, Tx: database.DBTxn}
	accountService := service.NewAccountService(database.Account, database.Payee, database.DBTxn)
	accountHandler := handler.NewAccountHandler(accountService)

	userService := service.NewUserService(database.User)
	userHandler := handler.NewUserHandler(userService)

	auditService := service.NewAuditService(database.DBTxn, database.AuditedTxn, database.Audit, database.Assignments)
	auditHandler := handler.NewAuditHandler(auditService)
	payeeService := service.NewPayeeService(database.Payee, database.PayeeRule, auditService)
	payeeHandler := handler.NewPayeeHandler(payeeService)

	categoryGroupService := service.NewCategoryGroupService(database.CategoryGroup)
	categoryGroupHandler := handler.NewCategoryGroupHandler(categoryGroupService)

	predictionService := service.NewPredictionService(database.Prediction, database.CipherPrediction)
	predictionHandler := handler.NewPredictionHandler(predictionService)

	cipherHttpTransport := httpclient.NewHttpTransport(config.CipherServiceURL)
	cipherDefaultHeaders := map[string][]string{}
	if config.InternalAuthToken != "" {
		cipherDefaultHeaders[utils.HeaderInternalToken] = []string{config.InternalAuthToken}
	}
	cipherTransportClient := transport.NewClient(
		config.CipherServiceName,
		cipherHttpTransport,
		transport.WithDefaultHeaders(cipherDefaultHeaders),
	)
	cipherClient := service.NewCipherClient(cipherTransportClient)
	agentClient := service.NewCipherAgentClient(cipherTransportClient)
	agentService := service.NewAgentService(agentClient, database.Agent, database.DBTxn)
	agentHandler := handler.NewAgentHandler(agentService)

	geocodeService := service.NewGeocodeService(config.NominatimURL, config.GeocodeCountryCodes)
	// Job queue. nil when JOB_DRIVER is unset; the store is also nil on memory.
	var broker job.Broker
	var jobStore job.JobStore
	jobs, err := factory.ConnectJob(ctx, factory.JobConfig{
		Driver:    config.JobDriver,
		BrokerURL: config.JobBrokerURL,
		StoreURL:  config.JobStoreURL,
		RedisURL:  config.RedisURL,
	})
	if err != nil {
		logger.Fatal("connect job queue", "error", err)
	}
	if jobs != nil {
		defer jobs.Close()
		broker = jobs.Broker
		jobStore = jobs.Store
	}

	receiptMemory := service.ReceiptMemory{Reads: database.ReceiptRead, Broker: broker}
	transactionService := service.NewTransactionService(
		database.Transaction,
		database.Budget,
		database.TransactionEmbedding,
		cipherClient,
		database.Prediction,
		database.CipherPrediction,
		database.PayeeRule,
		database.Account,
		database.Payee,
		database.Category,
		geocodeService,
		auditService,
		broker,
		receiptMemory,
	)
	transactionHandler := handler.NewTransactionHandler(transactionService)

	// Document bodies live in Postgres. Local disk stays available for anyone
	// who wants it, but the default keeps receipts inside the same backup and
	// the same failure domain as the rows that reference them.
	var documentStore storage.Store
	if strings.EqualFold(config.DocumentStorage, "local") {
		documentStore, err = storage.NewLocalStore(config.UploadsDir)
		if err != nil {
			logger.Logger(ctx).Error("failed to init uploads storage", "error", err)
			panic(err)
		}
		logger.Logger(ctx).Info("documents stored on local disk", "dir", config.UploadsDir)
	} else {
		if database.Pool == nil {
			logger.Fatal("DOCUMENT_STORAGE=postgres needs DATABASE_DRIVER=postgres; set DOCUMENT_STORAGE=local")
		}
		documentStore, err = storage.NewPostgresStore(database.Pool)
		if err != nil {
			logger.Logger(ctx).Error("failed to init document storage", "error", err)
			panic(err)
		}
		logger.Logger(ctx).Info("documents stored in postgres")
	}

	documentService := service.NewDocumentService(
		database.TransactionDocument,
		database.Transaction,
		database.Payee,
		documentStore,
		receiptMemory,
	)
	documentHandler := handler.NewDocumentHandler(documentService)
	transactionSourceHandler := handler.NewTransactionSourceHandler(
		service.NewTransactionSourceService(database.TransactionSource),
	)

	pushNotificationService := service.NewPushNotificationService(
		database.DevicePushToken,
		apiClient.NewExpoPushClient(config.ExpoPushURL),
	)
	expectedPayments := service.ExpectedPayments{Repo: database.ExpectedPayments, Sync: database.Alerts, Audit: database.AuditedTxn, Tx: database.DBTxn}
	alerts := service.Alerts{Repo: database.Alerts, Bills: bills, Expected: database.ExpectedPayments, Accounts: database.Account, Push: pushNotificationService, Months: database.MonthReviews}
	deviceHandler := handler.NewDeviceHandler(pushNotificationService)
	geocodeHandler := handler.NewGeocodeHandler(geocodeService)

	categoryService := service.NewCategoryService(
		database.Category,
		database.MonthlyBudget,
		database.Transaction,
		cipherClient,
		auditService,
	)
	categoryHandler := handler.NewCategoryHandler(categoryService)
	categoryGoalHandler := handler.NewCategoryGoalHandler(
		service.NewCategoryGoalService(database.CategoryGoal),
	)

	embeddingService := service.NewEmbeddingService(database.Embedding)
	embeddingHandler := handler.NewEmbeddingHandler(embeddingService)

	tagService := service.NewTagService(database.Tag)
	tagHandler := handler.NewTagHandler(tagService)

	authService := service.NewAuthService(database.Auth, database.GoogleProvider, database.DBTxn)
	authHandler := handler.NewAuthHandler(authService)

	onboardingHandler := handler.NewOnboardingHandler(
		service.NewOnboardingService(
			database.Budget,
			database.UserLLMModel,
		),
	)
	llmCredentialsBox, err := utils.NewSecretBox(config.LLMCredentialsKey)
	if err != nil {
		// Saving AI providers is refused until the key is set; nothing else depends on it.
		logger.Logger(ctx).Warn("user AI providers disabled", "error", err)
		llmCredentialsBox = nil
	}
	isDemoUser := service.NewDemoUserCheck(database.GoogleProvider, config.DemoMode)
	websocketHub := websocket.NewConnectionHub()
	budgetSharingHandler := handler.NewBudgetSharingHandler(service.NewBudgetSharingService(
		database.BudgetMember,
		database.BudgetInvite,
		auditService,
		database.Household,
		isDemoUser,
		websocketHub.DisconnectUser,
	))
	aiProviderHandler := handler.NewAIProviderHandler(service.NewAIProviderService(
		database.UserLLMProvider,
		llmCredentialsBox,
		isDemoUser,
	))
	aiUsageHandler := handler.NewAIUsageHandler(service.NewAIUsageService(database.LLMUsage))
	aiModelHandler := handler.NewAIModelHandler(service.NewAIModelService(
		database.UserLLMModel,
		service.NewCipherModelTester(cipherTransportClient),
		isDemoUser,
	))

	var demoHandler handler.DemoHandler
	if config.DemoMode {
		demoService := service.NewDemoService(
			authService,
			database.Auth,
			database.GoogleProvider,
			database.Budget,
			database.CategoryGroup,
			database.Category,
			database.Payee,
			database.Account,
			database.PayeeRule,
			database.DBTxn,
			database.BulkInserter,
			service.DemoAIConfig{
				Providers: database.UserLLMProvider,
				Models:    database.UserLLMModel,
				Box:       llmCredentialsBox,
				APIKey:    config.DemoOpenRouterAPIKey,
			},
		)
		demoHandler = handler.NewDemoHandler(demoService)
	}

	apiKeyService := service.NewApiKeyService(database.APIKey)
	apiKeyHandler := handler.NewAPIKeyHandler(apiKeyService)

	loanMetadataService := service.NewLoanMetadataService(database.LoanMetadata)
	loanMetadataHandler := handler.NewLoanMetadataHandler(loanMetadataService)

	reportService := service.NewReportService(database.Report)
	reportHandler := handler.NewReportHandler(reportService)

	pipelines, err := pipeline.Load()
	if err != nil {
		logger.Fatal("invalid pipeline definitions", "error", err)
	}
	pipelineStepHandler := handler.NewPipelineStepHandler(
		service.NewPipelineStepService(pipelines, database.PipelineStep, database.UserLLMModel),
	)
	var ingestClient *transport.Client
	if config.IngestServiceURL != "" {
		ingestHeaders := map[string][]string{}
		if config.InternalAuthToken != "" {
			ingestHeaders[utils.HeaderInternalToken] = []string{config.InternalAuthToken}
		}
		ingestClient = transport.NewClient(
			config.IngestServiceName,
			httpclient.NewHttpTransport(config.IngestServiceURL),
			transport.WithDefaultHeaders(ingestHeaders),
		)
	}
	bills.EmailFile, bills.Files = service.NewGmailFile(ingestClient), documentStore
	jobService := service.NewJobService(
		jobStore, broker, database.MailConnection, database.InboundMessage,
		service.WithStatementImports(database.StatementImport),
		service.WithReceipts(database.ReceiptUpload, database.ReceiptRead),
		service.WithReview(service.ReviewDeps{
			RefetchGmail: service.NewGmailRefetch(ingestClient),
			Accounts:     database.Account,
			Categories:   database.Category,
			Transactions: database.Transaction,
			LLMModels:    database.UserLLMModel,
		}),
	)
	jobHandler := handler.NewJobHandler(jobService)
	inboundMessageHandler := handler.NewInboundMessageHandler(service.NewInboundMessageService(database.InboundMessage))
	var scheduleStore job.ScheduleStore
	if jobs != nil {
		scheduleStore = jobs.Schedules
	}
	jobScheduleHandler := handler.NewJobScheduleHandler(
		service.NewJobScheduleService(scheduleStore, database.MailConnection),
	)

	mailConnectionHandler := handler.NewMailConnectionHandler(service.NewMailConnectionService(ingestClient))

	recurringTransactionService := service.NewRecurringTransactionService(
		database.RecurringTransaction,
		transactionService,
		database.DBTxn,
	)
	recurringTransactionHandler := handler.NewRecurringTransactionHandler(recurringTransactionService)

	predictionReviewService := service.NewPredictionReviewService(
		database.PredictionReview,
		database.Transaction,
		transactionService,
	)
	predictionReviewHandler := handler.NewPredictionReviewHandler(predictionReviewService)

	statementService := service.NewStatementService(
		database.StatementImport,
		database.Transaction,
		database.Account,
		database.Payee,
		database.Category,
		transactionService,
		auditService,
		broker,
		jobStore,
		documentStore,
		database.TransactionSource,
		database.StatementPassword,
		llmCredentialsBox,
		database.EMIPlans,
	)
	// Imports read in-process before jobs were cut off by the restart.
	statementService.FailInterrupted(appCtx)
	statementHandler := handler.NewStatementHandler(statementService)

	documentAccess := service.NewDocumentAccessPolicy(database.DocumentSharing, database.MailConnection, database.AuditedTxn)
	receiptHandler := handler.ReceiptHandler{Receipts: service.Receipts{
		Documents: database.TransactionDocument, Files: documentService, Access: documentAccess,
		Transactions: database.Transaction, Reads: database.ReceiptRead,
		Categories: database.Category,
		Broker:     broker, DBTxn: database.DBTxn, Memory: receiptMemory,
	}}

	websocketService := service.NewWebsocketService(websocketHub, allowedOrigins)
	receiptUploads := service.ReceiptUploads{
		Uploads: database.ReceiptUpload, Reads: database.ReceiptRead, Accounts: database.Account,
		TransactionRepo: database.Transaction, Transactions: transactionService, Payees: payeeService,
		Documents: documentService, Store: documentStore, Access: documentAccess,
		Broker: broker, Websocket: websocketService, DBTxn: database.DBTxn, Memory: receiptMemory,
	}
	receiptUploadHandler := handler.ReceiptUploadHandler{Uploads: receiptUploads}
	websocketHandler := handler.NewWebsocketHandler(websocketService)
	// go websocketHub.HandleBroadcastMessages() // run once
	if !config.PrivatePreview {
		go websocket.NewRedisStreamListener(redisClient, websocketHub).Listen(appCtx)
	}
	if jobs != nil && jobs.Updates != nil {
		forwarder := &service.JobUpdateForwarder{
			Source:      jobs.Updates,
			Websocket:   websocketService,
			Store:       jobStore,
			Connections: database.MailConnection,
		}
		go forwarder.Run(appCtx)
	}

	// Auth middleware
	authMiddleware := sharedMiddleware.Authenticate(factory.NewAuthenticators(
		ctx,
		factory.AuthConfig{JWTSecret: config.JWTSecret},
		database.APIKey,
		database.Auth,
	)...)
	rateLimitMiddleware := middleware.RateLimitMiddleware(service.NewRateLimitService(redisClient))
	budgetMiddleware := sharedMiddleware.BudgetIdMiddleware(database.BudgetMember)
	access := handler.DocumentAccess{Policy: documentAccess}
	preferences := router.Group("/api/document-sharing", authMiddleware, rateLimitMiddleware, budgetMiddleware, access.Load)
	preferences.GET("", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), access.Preference)
	preferences.PUT("", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), access.Preference)

	// Websocket routes
	{
		ws := router.Group("/ws")
		ws.Use(authMiddleware, rateLimitMiddleware, budgetMiddleware)
		ws.GET("", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), websocketHandler.Connect)
		ws.GET("/sessions", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), websocketHandler.GetSessions)
		ws.POST("/test-event", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), websocketHandler.SendTestEvent)
	}
	{
		api := router.Group("/api")
		api.GET("", healthPage) // simple health check

		// Public auth routes (no auth required)
		{
			authGroup := router.Group("/api/auth")
			authGroup.POST("/google", authHandler.LoginWithGoogle)
			authGroup.POST("/refresh", authHandler.RefreshToken)
			if config.DemoMode {
				authGroup.POST("/demo", demoHandler.LoginAsDemo)
			}
			// the refresh token in the body is the credential
			authGroup.POST("/logout", authHandler.Logout)
		}
		{
			logoutAllGroup := router.Group("/api/auth/logout-all")
			logoutAllGroup.Use(authMiddleware, rateLimitMiddleware)
			logoutAllGroup.POST("", middleware.RouteAuthMiddleware(sharedModel.ScopeAdmin), authHandler.LogoutAll)
		}

		// Protected routes - all require authentication
		{
			authUserGroup := router.Group("/api/auth/users")
			authUserGroup.Use(authMiddleware, rateLimitMiddleware)
			authUserGroup.GET("/me", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), authHandler.GetCurrentUser)
		}
		{
			// push tokens are user-scoped, not budget-scoped
			deviceGroup := router.Group("/api/devices")
			deviceGroup.Use(authMiddleware, rateLimitMiddleware)
			deviceGroup.POST(
				"/push-token",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				deviceHandler.RegisterPushToken,
			)
			deviceGroup.DELETE(
				"/push-token",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				deviceHandler.UnregisterPushToken,
			)
		}
		router.GET("/api/app/android", authMiddleware, rateLimitMiddleware,
			middleware.RouteAuthMiddleware(sharedModel.ScopeRead), handler.AndroidApk(config.AndroidApk, isDemoUser))
		{
			// No budget middleware: place lookup is not budget-scoped data.
			geocodeGroup := router.Group("/api/geocode")
			geocodeGroup.Use(authMiddleware, rateLimitMiddleware)
			geocodeGroup.GET(
				"/search",
				middleware.RouteAuthMiddleware(sharedModel.ScopeRead),
				geocodeHandler.Search,
			)
		}
		{
			agentGroup := router.Group("/api/agent")
			agentGroup.Use(authMiddleware, rateLimitMiddleware, budgetMiddleware)
			agentGroup.GET(
				"/conversations",
				middleware.RouteAuthMiddleware(sharedModel.ScopeRead),
				agentHandler.GetConversations,
			)
			agentGroup.GET(
				"/conversations/:id/messages",
				middleware.RouteAuthMiddleware(sharedModel.ScopeRead),
				agentHandler.GetConversationMessages,
			)
			agentGroup.GET(
				"/conversations/:id/usage",
				middleware.RouteAuthMiddleware(sharedModel.ScopeRead),
				agentHandler.ConversationUsage,
			)
			agentGroup.PATCH(
				"/conversations/:conversationId",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				agentHandler.UpdateConversation,
			)
			agentGroup.DELETE(
				"/conversations/:conversationId",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				agentHandler.DeleteConversation,
			)
			agentGroup.PATCH(
				"/conversations/:conversationId/message/:messageId",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				agentHandler.UpdateConversationMessageContent,
			)
			agentGroup.POST("/runs", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), agentHandler.CreateRun)
			agentGroup.GET("/runs/:id", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), agentHandler.GetRun)
			agentGroup.POST(
				"/runs/:id/cancel",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				agentHandler.CancelRun,
			)
			agentGroup.PATCH(
				"/:entity/:id/metadata",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				agentHandler.UpdateEntityMetadata,
			)
		}
		{
			apiKeyGroup := router.Group("/api/keys")
			apiKeyGroup.Use(authMiddleware, rateLimitMiddleware)
			apiKeyGroup.GET("", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), apiKeyHandler.GetAll)
			apiKeyGroup.GET("/:keyID", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), apiKeyHandler.GetByKeyID)
			apiKeyGroup.POST("", middleware.RouteAuthMiddleware(sharedModel.ScopeAdmin), apiKeyHandler.Create)
			apiKeyGroup.DELETE("/:keyID", middleware.RouteAuthMiddleware(sharedModel.ScopeAdmin), apiKeyHandler.Revoke)
		}
		{
			budgetGroup := router.Group("/api/budgets")
			budgetGroup.Use(authMiddleware, rateLimitMiddleware)
			budgetGroup.GET("", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), budgetHandler.List)
			budgetGroup.POST("", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), budgetHandler.Create)
			budgetGroup.PATCH("/:id", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), budgetHandler.UpdateById)
			// Not budget-scoped: a viewer may leave, and BudgetIdMiddleware
			// refuses a viewer's writes.
			budgetGroup.POST(
				"/:id/leave",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				budgetSharingHandler.Leave,
			)
		}
		{
			// The request's budget's people. Anyone in it can see who else is;
			// only the owner changes it.
			ownerOnly := sharedMiddleware.RequireBudgetRole(sharedModel.BudgetRoleOwner)
			memberGroup := router.Group("/api/budget-members")
			memberGroup.Use(authMiddleware, rateLimitMiddleware, budgetMiddleware)
			memberGroup.GET("", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), budgetSharingHandler.ListMembers)
			memberGroup.PUT(
				"/:userId",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				ownerOnly,
				budgetSharingHandler.UpdateMember,
			)
			memberGroup.DELETE(
				"/:userId",
				middleware.RouteAuthMiddleware(sharedModel.ScopeDelete),
				ownerOnly,
				budgetSharingHandler.RemoveMember,
			)

			budgetInviteGroup := router.Group("/api/budget-invites")
			budgetInviteGroup.Use(authMiddleware, rateLimitMiddleware, budgetMiddleware, ownerOnly)
			budgetInviteGroup.GET("", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), budgetSharingHandler.ListInvites)
			budgetInviteGroup.POST("", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), budgetSharingHandler.CreateInvite)
			budgetInviteGroup.DELETE(
				"/:id",
				middleware.RouteAuthMiddleware(sharedModel.ScopeDelete),
				budgetSharingHandler.RevokeInvite,
			)
		}
		{
			// Invites to the signed-in user, by their login emails. Not
			// budget-scoped: the invitee isn't a member yet.
			myInviteGroup := router.Group("/api/invites")
			myInviteGroup.Use(authMiddleware, rateLimitMiddleware)
			myInviteGroup.GET("", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), budgetSharingHandler.ListMyInvites)
			myInviteGroup.POST(
				"/:id/accept",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				budgetSharingHandler.AcceptInvite,
			)
			myInviteGroup.POST(
				"/:id/decline",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				budgetSharingHandler.DeclineInvite,
			)
		}
		{
			onboardingGroup := router.Group("/api/onboarding")
			onboardingGroup.Use(authMiddleware, rateLimitMiddleware, budgetMiddleware)
			onboardingGroup.GET("", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), onboardingHandler.Get)
			onboardingGroup.PATCH("", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), onboardingHandler.Update)
			onboardingGroup.POST(
				"/email-backfill",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				onboardingHandler.BackfillEmails,
			)
		}
		{
			// Providers belong to the user; the budget header is only needed
			// because cipher resolves a test call through the budget owner.
			aiProviderGroup := router.Group("/api/ai-providers")
			// Owner only: a shared budget runs on its owner's keys, and cipher's
			// test call resolves through the owner.
			aiProviderGroup.Use(
				authMiddleware, rateLimitMiddleware, budgetMiddleware,
				sharedMiddleware.RequireBudgetRole(sharedModel.BudgetRoleOwner),
			)
			aiProviderGroup.GET("", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), aiProviderHandler.List)
			aiProviderGroup.PUT(
				"/:provider",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				aiProviderHandler.Upsert,
			)
			aiProviderGroup.DELETE(
				"/:provider",
				middleware.RouteAuthMiddleware(sharedModel.ScopeDelete),
				aiProviderHandler.Delete,
			)
		}
		{
			// Models run with those keys. Each is tested (through cipher) before
			// it's saved or changed. Like keys, they belong to the user; the budget
			// header is only for cipher's test call.
			aiModelGroup := router.Group("/api/ai-models")
			aiModelGroup.Use(
				authMiddleware, rateLimitMiddleware, budgetMiddleware,
				sharedMiddleware.RequireBudgetRole(sharedModel.BudgetRoleOwner),
			)
			aiModelGroup.GET("", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), aiModelHandler.List)
			aiModelGroup.POST("", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), aiModelHandler.Create)
			aiModelGroup.PUT("/order", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), aiModelHandler.Reorder)
			aiModelGroup.PUT("/:id", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), aiModelHandler.Update)
			aiModelGroup.PUT(
				"/:id/enabled",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				aiModelHandler.SetEnabled,
			)
			aiModelGroup.PUT(
				"/:id/pricing",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				aiModelHandler.SetPricing,
			)
			aiModelGroup.PUT(
				"/:id/privacy",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				aiModelHandler.SetPrivacy,
			)
			aiModelGroup.POST(
				"/:id/default",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				aiModelHandler.SetDefault,
			)
			aiModelGroup.POST("/:id/test", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), aiModelHandler.Test)
			aiModelGroup.DELETE("/:id", middleware.RouteAuthMiddleware(sharedModel.ScopeDelete), aiModelHandler.Delete)
		}
		{
			// What the budget's model calls used and cost. Owner only: they run
			// on the owner's keys.
			aiUsageGroup := router.Group("/api/ai-usage")
			aiUsageGroup.Use(
				authMiddleware, rateLimitMiddleware, budgetMiddleware,
				sharedMiddleware.RequireBudgetRole(sharedModel.BudgetRoleOwner),
			)
			aiUsageGroup.GET("", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), aiUsageHandler.Summary)
		}
		{
			accountGroup := router.Group("/api/accounts")
			accountGroup.Use(authMiddleware, rateLimitMiddleware, budgetMiddleware)
			accountGroup.GET("/search", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), accountHandler.Search)
			accountGroup.GET("", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), accountHandler.List)
			accountGroup.POST("", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), accountHandler.Create)
			accountGroup.PATCH("/:id", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), accountHandler.Update)
			removal := handler.AccountRemoval{Service: service.AccountRemoval{Repo: database.AccountRemoval, Audit: database.AuditedTxn}}
			accountGroup.GET("/:id/usage", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), removal.Usage)
			accountGroup.DELETE("/:id", middleware.RouteAuthMiddleware(sharedModel.ScopeDelete), removal.Delete)
			valuations := handler.AssetValuations{Service: service.AssetValuations{Repo: database.AssetValuations, Audit: database.AuditedTxn}}
			accountGroup.GET("/:id/valuations", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), valuations.List)
			accountGroup.PUT("/:id/valuations", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), valuations.Save)
		}
		{
			h := handler.Bills{Service: bills, Message: jobService.SourceMessage}
			group := router.Group("/api/bills")
			group.Use(authMiddleware, rateLimitMiddleware, budgetMiddleware)
			group.GET("", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), access.Load, h.List)
			group.GET("/:id/files/:fileId", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), access.Load, h.SavedFile)
			group.POST("", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), h.Create)
			// for cipher only; see handler.Bills.File
			group.POST("/email-file", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), h.File)
			group.GET("/cards", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), h.CardDues)
			group.PUT("/:id/cards/:accountId", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), h.ConfirmCardDue)
			group.DELETE("/:id/cards/:accountId", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), h.ConfirmCardDue)
			group.GET("/suggestions", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), h.Suggestions)
			group.DELETE("/suggestions/:payeeId", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), h.DismissSuggestion)
			group.PUT("/:id", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), h.Update)
			group.GET("/:id/message", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), access.Load, h.SourceMessage)
			group.GET("/:id/message/files/:n", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), access.Load, h.SourceFile)
			group.GET("/:id/candidates", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), h.Candidates)
			group.PUT("/:id/payment/:transactionId", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), h.Match)
			group.DELETE("/:id/payment", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), h.Unmatch)
		}
		{
			h := handler.EMIPlans{Service: service.EMIPlans{Repo: database.EMIPlans, Audit: database.AuditedTxn}}
			group := router.Group("/api/emi-plans")
			group.Use(authMiddleware, rateLimitMiddleware, budgetMiddleware)
			group.GET("", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), h.List)
			group.PUT("", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), h.Save)
			group.DELETE("/:id", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), h.Delete)
			group.PUT("/:id/credit/:transactionId", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), h.SetCredit)
			group.DELETE("/:id/credit", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), h.SetCredit)
			group.PUT("/:id/instalments/:transactionId", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), h.SetInstalment)
			group.DELETE("/:id/instalments/:transactionId", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), h.SetInstalment)
		}
		{
			expected := handler.ExpectedPayments{Service: expectedPayments}
			group := router.Group("/api/expected-payments")
			group.Use(authMiddleware, rateLimitMiddleware, budgetMiddleware)
			group.GET("", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), expected.List)
			group.POST("", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), expected.Create)
			group.PUT("/:id", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), expected.Update)
			group.DELETE("/:id", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), expected.Delete)
			group.GET("/:id/candidates", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), expected.Candidates)
			group.PUT("/:id/refused/:transactionId", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), expected.Refuse)
			group.GET("/notices", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), expected.Notices)
			group.POST("/notices/:id", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), expected.AcceptNotice)
			group.DELETE("/notices/:id", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), expected.DismissNotice)
			group.PUT("/:id/matches/:transactionId", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), expected.Match)
			group.DELETE("/:id/matches/:transactionId", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), expected.Unmatch)
		}
		{
			userGroup := router.Group("/api/users")
			userGroup.Use(authMiddleware, rateLimitMiddleware, budgetMiddleware)
			userGroup.GET("/search", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), userHandler.Search)
			userGroup.PATCH("", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), userHandler.Update)
		}
		{
			groupGroup := router.Group("/api/category-groups")
			groupGroup.Use(authMiddleware, rateLimitMiddleware, budgetMiddleware)
			groupGroup.GET("", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), categoryGroupHandler.List)
			groupGroup.POST("", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), categoryGroupHandler.Create)
			groupGroup.PUT(":id", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), categoryGroupHandler.Update)
			groupGroup.DELETE(
				":id",
				middleware.RouteAuthMiddleware(sharedModel.ScopeDelete),
				categoryGroupHandler.DeleteById,
			)
		}
		{
			categoryGroup := router.Group("/api/categories")
			categoryGroup.Use(authMiddleware, rateLimitMiddleware, budgetMiddleware)
			categoryGroup.POST("/move", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), auditHandler.Move)
			household := handler.NewHouseholdHandler(service.NewHouseholdService(database.Household, database.AuditedTxn))
			people := router.Group("/api/household", authMiddleware, rateLimitMiddleware, budgetMiddleware)
			people.GET("", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), household.Get)
			people.POST("/people", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), household.Add)
			people.POST("/link", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), household.Link)
			people.POST("/owners", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), household.Owners)
			people.GET("/transactions/:id", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), household.Get)
			people.POST("/transactions/:id", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), household.Attribute)

			auditGroup := router.Group("/api/audit", authMiddleware, rateLimitMiddleware, budgetMiddleware)
			auditGroup.GET("", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), auditHandler.History)
			checkpoint := handler.Checkpoint(service.NewCheckpointService(database.StatementImport, auditService))
			auditGroup.GET("/transfer-candidates", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), auditHandler.TransferCandidates)
			auditGroup.POST("/transfer-candidates", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), auditHandler.TransferCandidates)
			auditGroup.GET("/transfers/:id", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), auditHandler.Transfer)
			auditGroup.POST("/transfers/:id", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), auditHandler.Transfer)
			auditGroup.GET("/checkpoints/:statement/:section", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), checkpoint)
			auditGroup.POST("/checkpoints/:statement/:section", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), checkpoint)
			auditGroup.GET("/plans/:month", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), auditHandler.Plan)
			auditGroup.POST("/plans/:month", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), auditHandler.Plan)
			auditGroup.GET("/:id/preview", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), auditHandler.Preview)
			auditGroup.POST("/:id/undo", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), auditHandler.Undo)
			categoryGroup.POST("", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), categoryHandler.Create)
			categoryGroup.GET("", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), categoryHandler.List)
			categoryGroup.GET(
				"/inflow",
				middleware.RouteAuthMiddleware(sharedModel.ScopeRead),
				categoryHandler.GetInflowBalance,
			)
			categoryGroup.PATCH(
				"/:id/:month",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				categoryHandler.UpdateBudget,
			)
			categoryGroup.GET("/search", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), categoryHandler.Search)
			categoryGroup.GET(":id", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), categoryHandler.GetById)
			categoryGroup.PUT(":id", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), categoryHandler.Update)
			categoryGroup.PUT(
				":id/details",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				categoryHandler.UpdateDetails,
			)
			categoryGroup.POST(
				":id/description/suggest",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				categoryHandler.SuggestDescription,
			)
			categoryGroup.PUT(
				":id/goal",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				categoryGoalHandler.Upsert,
			)
			categoryGroup.DELETE(
				":id/goal",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				categoryGoalHandler.Delete,
			)
			categoryGroup.DELETE(
				":id",
				middleware.RouteAuthMiddleware(sharedModel.ScopeDelete),
				categoryHandler.DeleteById,
			)
		}
		{
			transactionGroup := router.Group("/api/transactions")
			transactionGroup.Use(authMiddleware, rateLimitMiddleware, budgetMiddleware)
			transactionGroup.GET("", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), transactionHandler.List)
			transactionGroup.GET(
				"/normalized",
				middleware.RouteAuthMiddleware(sharedModel.ScopeRead),
				transactionHandler.ListNormalized,
			)
			transactionGroup.GET(
				"/facets",
				middleware.RouteAuthMiddleware(sharedModel.ScopeRead),
				transactionHandler.Facets,
			)
			transactionGroup.POST("", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), transactionHandler.Create)
			transactionGroup.PATCH(
				":id",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				transactionHandler.Update,
			)
			transactionGroup.PATCH(
				":id/status",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				transactionHandler.UpdateStatus,
			)
			transactionGroup.PATCH(
				":id/location",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				transactionHandler.UpdateLocation,
			)
			transactionGroup.DELETE(
				":id",
				middleware.RouteAuthMiddleware(sharedModel.ScopeDelete),
				transactionHandler.DeleteById,
			)
			transactionGroup.POST("bulk-approve", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), transactionHandler.BulkApprove)
			transactionGroup.POST(
				"bulk-delete",
				middleware.RouteAuthMiddleware(sharedModel.ScopeDelete),
				transactionHandler.BulkDelete,
			)
			transactionGroup.POST(
				":id/documents",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				documentHandler.Upload,
			)
			transactionGroup.POST(
				":id/documents/scan",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				documentHandler.UploadScan,
			)
			transactionGroup.GET(
				":id/documents",
				middleware.RouteAuthMiddleware(sharedModel.ScopeRead),
				access.Load, documentHandler.ListByTransaction,
			)
			transactionGroup.POST(
				":id/receipt",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				access.Load, receiptHandler.Read,
			)
			transactionGroup.GET(
				":id/receipt",
				middleware.RouteAuthMiddleware(sharedModel.ScopeRead),
				access.Load, receiptHandler.View,
			)
			transactionGroup.PUT(
				":id/receipt/items/:line",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				access.Load, receiptHandler.Place,
			)
			// for cipher only; see service.Receipts.File
			transactionGroup.GET(
				":id/receipt/files/:docId",
				middleware.RouteAuthMiddleware(sharedModel.ScopeRead),
				receiptHandler.File,
			)
			transactionGroup.GET(
				":id/sources",
				middleware.RouteAuthMiddleware(sharedModel.ScopeRead),
				access.Load, transactionSourceHandler.ListByTransaction,
			)
		}
		{
			receiptGroup := router.Group("/api/receipts")
			receiptGroup.Use(authMiddleware, rateLimitMiddleware, budgetMiddleware, access.Load)
			receiptGroup.GET("", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), receiptUploadHandler.List)
			receiptGroup.POST("", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), receiptUploadHandler.Add)
			receiptGroup.GET("/:id/file", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), receiptUploadHandler.File)
			receiptGroup.POST("/:id/finish", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), receiptUploadHandler.Finish)
			receiptGroup.POST("/:id/separate", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), receiptUploadHandler.Separate)
			receiptGroup.POST("/:id/read", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), receiptUploadHandler.Again)
			receiptGroup.DELETE("/:id", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), receiptUploadHandler.Clear)
		}
		{
			documentGroup := router.Group("/api/documents")
			documentGroup.Use(authMiddleware, rateLimitMiddleware, budgetMiddleware, access.Load)
			documentGroup.GET(
				"",
				middleware.RouteAuthMiddleware(sharedModel.ScopeRead),
				documentHandler.List,
			)
			documentGroup.GET(
				":docId/content",
				middleware.RouteAuthMiddleware(sharedModel.ScopeRead),
				documentHandler.Content,
			)
			documentGroup.DELETE(
				":docId",
				middleware.RouteAuthMiddleware(sharedModel.ScopeDelete),
				documentHandler.Delete,
			)
		}
		{
			statementGroup := router.Group("/api/statements")
			statementGroup.Use(authMiddleware, rateLimitMiddleware, budgetMiddleware, access.Load)
			statementGroup.GET("", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), statementHandler.List)
			statementGroup.POST("", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), statementHandler.Upload)
			statementGroup.GET(
				"passwords",
				middleware.RouteAuthMiddleware(sharedModel.ScopeRead),
				statementHandler.ListPasswords,
			)
			statementGroup.PUT(
				"passwords/:accountId",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				statementHandler.SetPassword,
			)
			statementGroup.GET(":id", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), statementHandler.Get)
			statementGroup.GET(":id/file", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), statementHandler.File)
			statementGroup.GET(":id/pdf", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), statementHandler.PDF)
			statementGroup.PATCH(
				":id/sections/:section",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				statementHandler.SetSectionAccount,
			)
			statementGroup.PUT(
				":id/sections/:section/aside/:transactionId",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				statementHandler.SetAside,
			)
			statementGroup.POST(
				":id/transactions",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				statementHandler.CreateMissing,
			)
			statementGroup.PUT(
				":id/rows/:rowId/link",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				statementHandler.LinkRow,
			)
			statementGroup.DELETE(
				":id/rows/:rowId/link",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				statementHandler.UnlinkRow,
			)
			statementGroup.POST(
				":id/links",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				statementHandler.Link,
			)
			statementGroup.PATCH(
				":id/rows/:rowId",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				statementHandler.EditRow,
			)
			statementGroup.DELETE(
				":id/rows/:rowId/edit",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				statementHandler.RevertRow,
			)
			statementGroup.PUT(
				":id/rows/:rowId/emi",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				statementHandler.SetRowEMI,
			)
			statementGroup.POST(
				":id/rows/:rowId/difference",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				statementHandler.AddDifference,
			)
			statementGroup.POST(
				":id/retry",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				statementHandler.Retry,
			)
			statementGroup.DELETE(
				":id",
				middleware.RouteAuthMiddleware(sharedModel.ScopeDelete),
				statementHandler.Delete,
			)
		}
		{
			payeeGroup := router.Group("/api/payees")
			payeeGroup.Use(authMiddleware, rateLimitMiddleware, budgetMiddleware)
			payeeGroup.GET("", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), payeeHandler.List)
			payeeGroup.GET("/search", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), payeeHandler.Search)
			payeeGroup.GET("/stats", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), payeeHandler.Stats)
			payeeGroup.GET("/rules", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), payeeHandler.ListRules)
			payeeGroup.POST("/merge", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), payeeHandler.Merge)
			payeeGroup.GET("/:id", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), payeeHandler.GetById)
			payeeGroup.GET("/:id/rules", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), payeeHandler.GetRules)
			payeeGroup.POST(
				"/:id/rules",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				payeeHandler.CreateRule,
			)
			payeeGroup.PATCH(
				"/:id/rules/:ruleId",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				payeeHandler.UpdateRule,
			)
			payeeGroup.DELETE(
				"/:id/rules/:ruleId",
				middleware.RouteAuthMiddleware(sharedModel.ScopeDelete),
				payeeHandler.DeleteRule,
			)
			payeeGroup.POST("", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), payeeHandler.Create)
			payeeGroup.PATCH(":id", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), payeeHandler.Update)
			payeeGroup.DELETE(":id", middleware.RouteAuthMiddleware(sharedModel.ScopeDelete), payeeHandler.DeleteById)
		}
		{
			tagGroup := router.Group("/api/tags")
			tagGroup.Use(authMiddleware, rateLimitMiddleware, budgetMiddleware)
			tagGroup.GET("", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), tagHandler.List)
			tagGroup.GET("/search", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), tagHandler.Search)
			tagGroup.POST("", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), tagHandler.Create)
			tagGroup.PATCH(":id", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), tagHandler.Update)
			tagGroup.DELETE(":id", middleware.RouteAuthMiddleware(sharedModel.ScopeDelete), tagHandler.DeleteById)
		}
		{
			predictionGroup := router.Group("/api/predictions")
			predictionGroup.Use(authMiddleware, rateLimitMiddleware, budgetMiddleware, access.Load)
			predictionGroup.GET("", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), predictionHandler.List)
			predictionGroup.GET(
				"/cipher",
				middleware.RouteAuthMiddleware(sharedModel.ScopeRead),
				predictionHandler.ListCipherPredictions,
			)
			predictionGroup.GET(
				"/transactions/:transactionId",
				middleware.RouteAuthMiddleware(sharedModel.ScopeRead),
				predictionHandler.GetByTransactionID,
			)
			predictionGroup.GET(
				"/review",
				middleware.RouteAuthMiddleware(sharedModel.ScopeRead),
				predictionReviewHandler.Queue,
			)
			predictionGroup.POST(
				"/review/:id",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				predictionReviewHandler.Review,
			)
			predictionGroup.GET(
				"/learning",
				middleware.RouteAuthMiddleware(sharedModel.ScopeRead),
				transactionHandler.LearningStatus,
			)
			predictionGroup.POST(
				"/learning/backfill",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				transactionHandler.BackfillLearning,
			)
			predictionGroup.POST("", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), predictionHandler.Create)
			predictionGroup.PATCH(
				":id",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				predictionHandler.Update,
			)
			predictionGroup.DELETE(
				":id",
				middleware.RouteAuthMiddleware(sharedModel.ScopeDelete),
				predictionHandler.DeleteById,
			)
		}
		{
			embeddingGroup := router.Group("/api/embeddings")
			embeddingGroup.Use(authMiddleware, rateLimitMiddleware)
			embeddingGroup.POST("", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), embeddingHandler.Create)
			embeddingGroup.GET(
				"/search",
				middleware.RouteAuthMiddleware(sharedModel.ScopeRead),
				embeddingHandler.Search,
			)
		}
		{
			loanMetadataGroup := router.Group("/api/loan-metadata")
			loanMetadataGroup.Use(authMiddleware, rateLimitMiddleware, budgetMiddleware)
			links := handler.LoanLinks{Service: service.LoanLinks{Repo: database.LoanLinks, Audit: database.AuditedTxn, Report: database.Report}}
			loanMetadataGroup.GET("/links", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), links.List)
			loanMetadataGroup.POST("/links", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), links.Save)
			loanMetadataGroup.POST("/links/review", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), links.Review)
			loanMetadataGroup.GET("/:accountId/balance-checks", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), links.Checks)
			loanMetadataGroup.PUT("/:accountId/balance-checks", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), links.SaveCheck)
			loanMetadataGroup.GET("/:accountId/prepayments", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), links.Postings)
			loanMetadataGroup.GET("/:accountId/prepayments/quote", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), links.Quote)
			loanMetadataGroup.PUT("/:accountId/prepayments/:paymentId", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), links.SavePrepayment)
			loanMetadataGroup.DELETE("/:accountId/prepayments/:paymentId", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), links.RemovePrepayment)
			loanMetadataGroup.PUT("/:accountId/settlement", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), links.Settle)
			loanMetadataGroup.DELETE("/:accountId/settlement", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), links.Reopen)
			loanMetadataGroup.GET("", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), loanMetadataHandler.List)
			loanMetadataGroup.GET(
				":accountId",
				middleware.RouteAuthMiddleware(sharedModel.ScopeRead),
				loanMetadataHandler.GetByAccountId,
			)
			loanMetadataGroup.POST(
				"",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				loanMetadataHandler.Create,
			)
			loanMetadataGroup.PATCH(
				":accountId",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				loanMetadataHandler.Update,
			)
			loanMetadataGroup.DELETE(
				":accountId",
				middleware.RouteAuthMiddleware(sharedModel.ScopeDelete),
				loanMetadataHandler.Delete,
			)
		}
		{
			recurringGroup := router.Group("/api/recurring-transactions")
			recurringGroup.Use(authMiddleware, rateLimitMiddleware, budgetMiddleware)
			recurringGroup.GET(
				"",
				middleware.RouteAuthMiddleware(sharedModel.ScopeRead),
				recurringTransactionHandler.List,
			)
			recurringGroup.POST(
				"",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				recurringTransactionHandler.Create,
			)
			recurringGroup.POST(
				"/run",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				recurringTransactionHandler.Run,
			)
			recurringGroup.PATCH(
				":id",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				recurringTransactionHandler.Update,
			)
			recurringGroup.DELETE(
				":id",
				middleware.RouteAuthMiddleware(sharedModel.ScopeDelete),
				recurringTransactionHandler.DeleteById,
			)
		}
		{
			reportGroup := router.Group("/api/reports")
			reportGroup.Use(authMiddleware, rateLimitMiddleware, budgetMiddleware)
			reportGroup.GET(
				"/spending",
				middleware.RouteAuthMiddleware(sharedModel.ScopeRead),
				reportHandler.GetSpending,
			)
			reportGroup.GET(
				"/income-expense",
				middleware.RouteAuthMiddleware(sharedModel.ScopeRead),
				reportHandler.GetIncomeExpense,
			)
			reportGroup.GET(
				"/networth",
				middleware.RouteAuthMiddleware(sharedModel.ScopeRead),
				reportHandler.GetNetWorth,
			)
			reportGroup.GET(
				"/cashflow",
				middleware.RouteAuthMiddleware(sharedModel.ScopeRead),
				reportHandler.GetCashFlow,
			)
			reportGroup.GET(
				"/loans",
				middleware.RouteAuthMiddleware(sharedModel.ScopeRead),
				reportHandler.GetLoanHistories,
			)
		}
		{
			// The budget's pipeline settings: every system pipeline (shared/pipeline)
			// with the budget's step overrides applied.
			pipelinesGroup := router.Group("/api/pipelines")
			pipelinesGroup.Use(authMiddleware, rateLimitMiddleware, budgetMiddleware)
			pipelinesGroup.GET("", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), pipelineStepHandler.List)
			pipelinesGroup.PUT(
				"/:pipeline/steps/:step",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				pipelineStepHandler.Update,
			)
			pipelinesGroup.DELETE(
				"/:pipeline/steps/:step",
				middleware.RouteAuthMiddleware(sharedModel.ScopeDelete),
				pipelineStepHandler.Reset,
			)
		}
		{
			mailConnectionGroup := router.Group("/api/mail-connections")
			mailConnectionGroup.Use(authMiddleware, rateLimitMiddleware, budgetMiddleware, sharedMiddleware.RequireBudgetRole(sharedModel.BudgetRoleOwner, sharedModel.BudgetRoleEditor))
			mailConnectionGroup.GET(
				"",
				middleware.RouteAuthMiddleware(sharedModel.ScopeRead),
				mailConnectionHandler.List,
			)
			mailConnectionGroup.POST(
				"",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				mailConnectionHandler.Connect,
			)
			mailConnectionGroup.PATCH(
				"/:id",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				mailConnectionHandler.Update,
			)
			mailConnectionGroup.DELETE(
				"/:id",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				mailConnectionHandler.Disconnect,
			)
			mailConnectionGroup.POST("/:id/sync", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), mailConnectionHandler.Sync)
			monthReviews := handler.MonthReviews{Service: service.MonthReviews{Repo: database.MonthReviews}}
			planning := router.Group("/api/planning", authMiddleware, rateLimitMiddleware, budgetMiddleware)
			planning.GET("/months/:month", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), monthReviews.Get)
			planning.GET("/months/:month/categories/:id", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), monthReviews.Detail)
			planning.PUT("/months/:month/reviewed", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), monthReviews.Reviewed)
			forecasts := service.Forecasts{Repo: database.Forecasts, Bills: bills, Expected: database.ExpectedPayments, EMIs: database.EMIPlans, Accounts: database.Account}
			forecast := handler.Forecasts{Service: forecasts}
			planning.GET("/forecast", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), forecast.Balances)
			planning.GET("/preview", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), forecast.Months)
			planning.PUT("/minimums/:id", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), forecast.SetMinimum)
			planGoals := service.PlanGoals{Repo: database.PlanGoals, Forecasts: forecasts, Reports: database.Report, Loans: database.LoanMetadata, Targets: database.CategoryGoal, Audit: database.AuditedTxn}
			goals := handler.PlanGoals{Service: planGoals}
			planning.GET("/health", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), handler.Health{Service: service.Health{Goals: planGoals, Reports: reportService}}.Get)
			planning.GET("/goals", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), goals.List)
			planning.GET("/goals/options", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), goals.Options)
			planning.POST("/goals", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), goals.Create)
			planning.PUT("/goals/:id", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), goals.Update)
			planning.DELETE("/goals/:id", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), goals.Delete)
			scenarios := handler.Scenarios{Service: service.Scenarios{Repo: database.Scenarios, Goals: planGoals}}
			planning.GET("/scenarios", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), scenarios.List)
			planning.GET("/scenarios/compare", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), scenarios.Compare)
			planning.POST("/scenarios", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), scenarios.Create)
			planning.PUT("/scenarios/:id", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), scenarios.Update)
			planning.DELETE("/scenarios/:id", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), scenarios.Delete)
			planning.POST("/goals/:id/targets", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), goals.Apply)
			alertHandler := handler.Alerts{Service: alerts}
			alertGroup := router.Group("/api/alerts")
			alertGroup.Use(authMiddleware, rateLimitMiddleware, budgetMiddleware)
			alertGroup.GET("", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), alertHandler.List)
			alertGroup.PUT("/read", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), alertHandler.ReadAll)
			alertGroup.PUT("/:id/read", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), alertHandler.Read)
			agents := handler.AgentConnections{Service: service.AgentConnections{Repo: database.AgentConnection}}
			agentGroup := router.Group("/api/agent-connections", authMiddleware, rateLimitMiddleware, budgetMiddleware)
			agentGroup.GET("", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), agents.List)
			agentGroup.POST("", middleware.RouteAuthMiddleware(sharedModel.ScopeAdmin), agents.Create)
			agentGroup.PUT("/:id", middleware.RouteAuthMiddleware(sharedModel.ScopeAdmin), agents.Update)
			// Without the budget check, which would refuse a viewer.
			router.DELETE("/api/agent-connections/:id", authMiddleware, rateLimitMiddleware, middleware.RouteAuthMiddleware(sharedModel.ScopeAdmin), agents.Revoke)
			// Connected agents sign in with a key of their own, so none of the
			// usual middleware applies.
			agentProxy, err := handler.AgentProxy{Cipher: config.CipherServiceURL, Limit: service.NewRateLimitService(redisClient)}.Handler()
			if err != nil {
				logger.Fatal("invalid CIPHER_SERVICE_URL", "error", err)
			}
			router.Any("/api/mcp", agentProxy)

			learned, err := handler.MemoryProxy(config.CipherServiceURL, config.InternalAuthToken)
			if err != nil {
				logger.Fatal("invalid CIPHER_SERVICE_URL", "error", err)
			}
			memoryGroup := router.Group("/api/memory", authMiddleware, rateLimitMiddleware, budgetMiddleware)
			memoryGroup.GET("", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), learned)
			memoryGroup.PUT("/:id", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), learned)
			memoryGroup.DELETE("/:id", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), learned)
			memoryGroup.GET("/payments/:id", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), learned)
			memoryGroup.PUT("/payments/:id", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), learned)
			syncStatus := handler.SyncStatus{Repo: database.SyncStatus}
			router.GET("/api/sync-status", authMiddleware, rateLimitMiddleware, budgetMiddleware, middleware.RouteAuthMiddleware(sharedModel.ScopeRead), syncStatus.Get)
			mailConnectionGroup.GET(
				"/:id/backfill",
				middleware.RouteAuthMiddleware(sharedModel.ScopeRead),
				mailConnectionHandler.BackfillCandidates,
			)
			mailConnectionGroup.POST(
				"/:id/backfill",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				mailConnectionHandler.Backfill,
			)

			jobGroup := router.Group("/api/jobs")
			jobGroup.Use(authMiddleware, rateLimitMiddleware, budgetMiddleware, access.Load)
			jobGroup.GET("", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), jobHandler.List)
			jobGroup.GET("/schedules", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), jobScheduleHandler.List)
			jobGroup.GET("/:id", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), jobHandler.Get)
			jobGroup.POST(
				"/retry-failed",
				middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
				jobHandler.RetryFailed,
			)
			jobGroup.POST("/:id/run-again", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), jobHandler.RunAgain)
			jobGroup.POST("/:id/continue", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), jobHandler.Continue)
			jobGroup.POST("/:id/dismiss", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), jobHandler.Dismiss)
			jobGroup.POST("/:id/retry", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), jobHandler.Retry)
			jobGroup.POST("/:id/cancel", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), jobHandler.Cancel)

			messageGroup := router.Group("/api/messages")
			messageGroup.Use(authMiddleware, rateLimitMiddleware, budgetMiddleware, access.Load)
			messageGroup.GET("", middleware.RouteAuthMiddleware(sharedModel.ScopeRead), inboundMessageHandler.List)
			messageGroup.POST("/rerun", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), jobHandler.Rerun)
			messageGroup.POST("/:id/create", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), jobHandler.CreateFromReview)
			messageGroup.POST("/:id/continue", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), jobHandler.ContinueMessage)
			messageGroup.POST("/:id/same", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), jobHandler.SamePayment)
			messageGroup.POST("/:id/dismiss", middleware.RouteAuthMiddleware(sharedModel.ScopeWrite), jobHandler.DismissMessage)
		}
	}
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)

	// Recurring transactions scheduler. Materialization is driven by each rule's next_date, so a missed
	// tick (or a restart) is caught up on the following pass.
	go func() {
		if config.PrivatePreview {
			return
		}
		schedulerCtx := utils.WithInternalAuthToken(
			utils.WithLocalService(appCtx, config.ServiceName),
			config.InternalAuthToken,
		)
		runRecurring := func() {
			result, err := recurringTransactionService.RunDueAllBudgets(schedulerCtx)
			if err != nil {
				logger.Logger(schedulerCtx).Error("recurring transactions run failed", "error", err)
				return
			}
			if err := bills.Refresh(schedulerCtx, nil); err != nil {
				logger.Logger(schedulerCtx).Error("bills refresh failed", "error", err)
			}
			if err := alerts.RefreshAll(schedulerCtx); err != nil {
				logger.Logger(schedulerCtx).Error("reminders refresh failed", "error", err)
			}
			if result.Created > 0 || result.Skipped > 0 {
				logger.Logger(schedulerCtx).Info(
					"recurring transactions run complete",
					"created", result.Created,
					"skipped", result.Skipped,
				)
			}
		}

		// let the server finish coming up before the first pass
		select {
		case <-time.After(30 * time.Second):
			runRecurring()
		case <-schedulerCtx.Done():
			return
		}

		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				runRecurring()
			case <-schedulerCtx.Done():
				return
			}
		}
	}()

	// Job worker: the message pipeline's last steps. Off without a job queue.
	messageJobService := service.NewMessageJobService(service.MessageJobDeps{
		Transactions: transactionService,
		Payees:       payeeService,
		Predictions:  predictionService,
		Websocket:    websocketService,
		Push:         pushNotificationService,
		DBTxn:        database.DBTxn,

		TransactionRepo:    database.Transaction,
		Accounts:           database.Account,
		Categories:         database.Category,
		Broker:             broker,
		TransactionSources: database.TransactionSource,
		CipherPredictions:  database.CipherPrediction,
		InboundMessages:    database.InboundMessage,
	})
	workerErr := make(chan error, 1)
	workerDone := make(chan struct{})
	go func() {
		defer close(workerDone)
		err := jobWorker.Setup(appCtx, jobWorker.Deps{
			Queues:     config.JobQueues,
			Broker:     broker,
			Messages:   messageJobService,
			Statements: statementService,
			Bills:      bills,
			Expected:   expectedPayments,
			Receipts:   receiptUploads,
		})
		if err != nil {
			workerErr <- err
		}
	}()

	port := os.Getenv("PORT")
	if port == "" {
		port = "5151"
	}
	go func() {
		if err := router.Run("0.0.0.0:" + port); err != nil && err != http.ErrServerClosed {
			logger.Logger(ctx).Error("http server error", "error", err)
		}
	}()

	select {
	case <-quit:
	case err := <-workerErr:
		logger.Logger(ctx).Error("unexpected worker error", "error", err)
	}
	cancel()
	logger.Logger(ctx).Info("server shutdown")

	// Let running jobs finish before the deferred Close calls.
	select {
	case <-workerDone:
	case <-time.After(workerShutdownTimeout):
		logger.Logger(ctx).Error("job worker didn't stop in time")
	}
}
