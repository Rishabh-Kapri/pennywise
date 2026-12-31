package main

import (
	"context"
	"strings"

	"github.com/redis/go-redis/v9"

	apiClient "github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/client"
	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/config"
	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/storage"
	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/websocket"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/factory"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/httpclient"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/pipeline"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/transport"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// app is the process's connections and the services more than one feature uses.
// Services of a single feature are built where its routes are.
type app struct {
	config        config.Config
	telemetryName string
	db            *factory.Database
	redis         *redis.Client
	// jobs has a nil Broker when JOB_DRIVER is unset; its Store is also nil on
	// the memory driver.
	jobs   *factory.JobConn
	cipher *transport.Client
	ingest *transport.Client // nil when INGEST_SERVICE_URL is unset
	// credentials seals AI keys and statement passwords; nil without
	// LLM_CREDENTIALS_KEY.
	credentials *utils.SecretBox
	documents   storage.Store
	pipelines   *pipeline.Catalog
	hub         websocket.ConnectionHub

	audit         *service.AuditService
	sessions      *service.AuthSessions
	logins        *service.Logins
	userRemoval   service.UserRemoval
	isDemoUser    service.IsDemoUser
	geocode       service.GeocodeService
	push          *service.PushNotificationService
	websocket     service.WebsocketService
	payees        service.PayeeService
	predictions   service.PredictionService
	transactions  service.Transactions
	statements    service.Statements
	recurring     *service.RecurringTransactionService
	bills         service.Bills
	alerts        service.Alerts
	files         *service.DocumentService
	access        *service.DocumentAccessPolicy
	receipts      service.ReceiptUploads
	receiptMemory service.ReceiptMemory
	receiptReader service.Receipts

	emailedReceipts service.EmailedReceipts
	expected        service.ExpectedPayments
	jobServices     service.Jobs
}

func newApp(
	ctx context.Context,
	config config.Config,
	db *factory.Database,
	redisClient *redis.Client,
	jobs *factory.JobConn,
) *app {
	a := &app{config: config, db: db, redis: redisClient, jobs: jobs}
	a.cipher = internalClient(config, config.CipherServiceName, config.CipherServiceURL)
	if config.IngestServiceURL != "" {
		a.ingest = internalClient(config, config.IngestServiceName, config.IngestServiceURL)
	}
	a.credentials = newCredentialsBox(ctx, config)
	a.documents = newDocumentStore(ctx, config, db)
	pipelines, err := pipeline.Load()
	if err != nil {
		logger.Fatal("invalid pipeline definitions", "error", err)
	}
	a.pipelines = pipelines
	a.hub = websocket.NewConnectionHub()

	a.audit = service.NewAuditService(db.DBTxn, db.AuditedTxn, db.Audit, db.Assignments)
	a.sessions = service.NewAuthSessions(config.JWTSecret, db.Auth, db.DBTxn)
	a.logins = service.NewLogins(config, db.Auth, db.GoogleProvider, a.sessions, db.DBTxn)
	a.userRemoval = service.UserRemoval{Auth: a.logins, Repo: db.UserRemoval}
	if strings.EqualFold(config.DocumentStorage, "local") {
		a.userRemoval.LocalFiles = a.documents
	}
	a.isDemoUser = service.NewDemoUserCheck(db.GoogleProvider, config.DemoMode)
	a.geocode = service.NewGeocodeService(config.NominatimURL, config.GeocodeCountryCodes)
	a.push = service.NewPushNotificationService(db.DevicePushToken, apiClient.NewExpoPushClient(config.ExpoPushURL))
	a.websocket = service.NewWebsocketService(a.hub, allowedOrigins(config))
	a.payees = service.NewPayeeService(db.Payee, db.Budget, a.audit)
	a.predictions = service.NewPredictionService(db.Prediction, db.CipherPrediction)
	a.receiptMemory = service.ReceiptMemory{Reads: db.ReceiptRead, Broker: jobs.Broker}
	a.jobServices = a.newJobs()
	a.expected = service.ExpectedPayments{Repo: db.ExpectedPayments, Sync: db.Alerts, Audit: db.AuditedTxn, Tx: db.DBTxn}
	a.transactions = a.newTransactions()
	a.statements = a.newStatements()
	a.files = service.NewDocumentService(db.TransactionDocument, db.Transaction, db.Payee, a.documents, a.receiptMemory)
	a.access = service.NewDocumentAccessPolicy(db.DocumentSharing, db.MailConnection, db.AuditedTxn)
	a.receipts = a.newReceiptUploads()
	a.emailedReceipts = service.EmailedReceipts{
		Repo: db.EmailedReceipt, Reads: db.ReceiptRead, Mailboxes: db.MailConnection,
		Files: a.documents, Memory: a.receiptMemory, Tx: db.DBTxn,
	}
	a.receiptReader = service.Receipts{
		Documents:    db.TransactionDocument,
		Files:        a.files,
		Access:       a.access,
		Transactions: db.Transaction,
		Categories:   db.Category,
		Memory:       a.receiptMemory,
		Reads:        db.ReceiptRead,
		Broker:       jobs.Broker,
		DBTxn:        db.DBTxn,
		Models:       db.UserLLMModel,
	}
	a.recurring = service.NewRecurringTransactionService(db.RecurringTransaction, a.transactions.Writer, db.DBTxn)
	a.bills = service.Bills{
		Repo: db.Bills, Rules: db.RecurringTransaction, Audit: db.AuditedTxn, Tx: db.DBTxn,
		EmailFile: service.NewGmailFile(a.ingest), Files: a.documents,
	}
	a.alerts = service.Alerts{
		Repo:     db.Alerts,
		Bills:    a.bills,
		Expected: db.ExpectedPayments,
		Accounts: db.Account,
		Push:     a.push,
		Months:   db.MonthReviews,

		Websocket: a.websocket,
	}
	return a
}

func (a *app) newTransactions() service.Transactions {
	return service.NewTransactions(service.TransactionDeps{
		Transactions: a.db.Transaction,
		Budgets:      a.db.Budget,
		Accounts:     a.db.Account,
		Payees:       a.db.Payee,
		Categories:   a.db.Category,
		Memory:       a.receiptMemory,
		Predictions:  a.db.CipherPrediction,
		PayeeRules:   a.db.PayeeRule,
		Embeddings:   a.db.TransactionEmbedding,
		Cipher:       service.NewCipherClient(a.cipher),
		Geocode:      a.geocode,
		Tx:           a.audit,
		Broker:       a.jobs.Broker,
	})
}

func (a *app) newStatements() service.Statements {
	return service.NewStatements(service.StatementDeps{
		Imports:      a.db.StatementImport,
		Transactions: a.db.Transaction,
		Accounts:     a.db.Account,
		Payees:       a.db.Payee,
		Categories:   a.db.Category,
		Sources:      a.db.TransactionSource,
		EMIs:         a.db.EMIPlans,
		Passwords:    a.db.StatementPassword,
		Tx:           a.audit,
		Files:        a.documents,
		Box:          a.credentials,
		Broker:       a.jobs.Broker,
		JobStore:     a.jobs.Store,
		Booker:       a.transactions.Writer,
	})
}

func (a *app) newReceiptUploads() service.ReceiptUploads {
	return service.NewReceiptUploads(service.ReceiptUploadDeps{
		Memory:          a.receiptMemory,
		Uploads:         a.db.ReceiptUpload,
		Reads:           a.db.ReceiptRead,
		Accounts:        a.db.Account,
		TransactionRepo: a.db.Transaction,
		Transactions:    a.transactions.Writer,
		Payees:          a.payees,
		Documents:       a.files,
		Store:           a.documents,
		Access:          a.access,
		Broker:          a.jobs.Broker,
		Websocket:       a.websocket,
		DBTxn:           a.db.DBTxn,
	})
}

func (a *app) newJobs() service.Jobs {
	return service.NewJobs(service.JobDeps{
		Store:        a.jobs.Store,
		Broker:       a.jobs.Broker,
		Schedules:    a.jobs.Schedules,
		Connections:  a.db.MailConnection,
		Messages:     a.db.InboundMessage,
		Statements:   a.db.StatementImport,
		Uploads:      a.db.ReceiptUpload,
		Reads:        a.db.ReceiptRead,
		Usage:        a.db.LLMUsage,
		Accounts:     a.db.Account,
		Categories:   a.db.Category,
		Transactions: a.db.Transaction,
		LLMModels:    a.db.UserLLMModel,
		RefetchGmail: service.NewGmailRefetch(a.ingest),
		Websocket:    a.websocket,
	})
}

func (a *app) newMessageJobs() service.MessageJobs {
	return service.NewMessageJobs(service.MessageJobDeps{
		Transactions: a.transactions.Writer,
		Payees:       a.payees,
		Predictions:  a.predictions,
		Websocket:    a.websocket,
		Push:         a.push,
		DBTxn:        a.db.DBTxn,

		TransactionRepo:    a.db.Transaction,
		Accounts:           a.db.Account,
		Categories:         a.db.Category,
		Broker:             a.jobs.Broker,
		TransactionSources: a.db.TransactionSource,
		InboundMessages:    a.db.InboundMessage,
	})
}

func (a *app) newDemoService() *service.DemoService {
	return service.NewDemoService(service.DemoDeps{
		Sessions: a.sessions,
		AI: service.DemoAIConfig{
			Providers: a.db.UserLLMProvider,
			Models:    a.db.UserLLMModel,
			Box:       a.credentials,
			APIKey:    a.config.DemoOpenRouterAPIKey,
		},
		Users:          a.db.Auth,
		Providers:      a.db.GoogleProvider,
		Budgets:        a.db.Budget,
		CategoryGroups: a.db.CategoryGroup,
		Categories:     a.db.Category,
		Payees:         a.db.Payee,
		Accounts:       a.db.Account,
		PayeeRules:     a.db.PayeeRule,
		Tx:             a.db.DBTxn,
		Bulk:           a.db.BulkInserter,
	})
}

// internalClient calls another of our services, as this one.
func internalClient(config config.Config, name, url string) *transport.Client {
	headers := map[string][]string{}
	if config.InternalAuthToken != "" {
		headers[utils.HeaderInternalToken] = []string{config.InternalAuthToken}
	}
	return transport.NewClient(name, httpclient.NewHttpTransport(url), transport.WithDefaultHeaders(headers))
}

func newCredentialsBox(ctx context.Context, config config.Config) *utils.SecretBox {
	box, err := utils.NewSecretBox(config.LLMCredentialsKey)
	if err != nil {
		// Saving AI providers is refused until the key is set; nothing else depends on it.
		logger.Logger(ctx).Warn("user AI providers disabled", "error", err)
		return nil
	}
	return box
}

// newDocumentStore picks where uploads are kept. The default, Postgres, keeps
// receipts inside the same backup and the same failure domain as the rows that
// reference them. Local disk stays available for anyone who wants it.
func newDocumentStore(ctx context.Context, config config.Config, db *factory.Database) storage.Store {
	if strings.EqualFold(config.DocumentStorage, "local") {
		store, err := storage.NewLocalStore(config.UploadsDir)
		if err != nil {
			logger.Logger(ctx).Error("failed to init uploads storage", "error", err)
			panic(err)
		}
		logger.Logger(ctx).Info("documents stored on local disk", "dir", config.UploadsDir)
		return store
	}
	if db.Pool == nil {
		logger.Fatal("DOCUMENT_STORAGE=postgres needs DATABASE_DRIVER=postgres; set DOCUMENT_STORAGE=local")
	}
	store, err := storage.NewPostgresStore(db.Pool)
	if err != nil {
		logger.Logger(ctx).Error("failed to init document storage", "error", err)
		panic(err)
	}
	logger.Logger(ctx).Info("documents stored in postgres")
	return store
}
