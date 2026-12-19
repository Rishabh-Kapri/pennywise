package pubsub

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/Rishabh-Kapri/pennywise/backend/go-gmail/pkg/auth"
	c "github.com/Rishabh-Kapri/pennywise/backend/go-gmail/pkg/client"
	"github.com/Rishabh-Kapri/pennywise/backend/go-gmail/pkg/config"
	"github.com/Rishabh-Kapri/pennywise/backend/go-gmail/pkg/gmail"
	"github.com/Rishabh-Kapri/pennywise/backend/go-gmail/pkg/parser"
	"github.com/Rishabh-Kapri/pennywise/backend/go-gmail/pkg/temporal"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/httpclient"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	sharedTemporal "github.com/Rishabh-Kapri/pennywise/backend/shared/temporal"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/transport"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"

	"cloud.google.com/go/pubsub"
	"google.golang.org/api/option"

	enums "go.temporal.io/api/enums/v1"
	"go.temporal.io/api/serviceerror"
	tc "go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
)

type GmailPushPayload struct {
	EmailAddress string `json:"emailAddress"`
	HistoryID    uint64 `json:"historyId"`
}

type EventProcessor struct {
	temporalClient tc.Client
	internalToken  string
}

type EventData struct {
	Email     string `json:"emailAddress"`
	HistoryId uint64 `json:"historyId"`
}

// handle returns true only for terminal inputs or a durable workflow start.
// Temporal owns deduplication, including concurrent and out-of-order pushes.
func (p *EventProcessor) handle(ctx context.Context, data []byte) bool {
	ctx = utils.WithInternalAuthToken(utils.WithLocalService(ctx, "gmail-pubsub"), p.internalToken)
	ctx = utils.WithOriginService(ctx, "gmail-pubsub")
	ctx = utils.WithCorrelationID(ctx, utils.NewCorrelationID())
	log := logger.Logger(ctx)
	var m EventData
	if err := json.Unmarshal(data, &m); err != nil || m.Email == "" || m.HistoryId == 0 {
		log.Warn("discarding malformed Gmail push")
		return true
	}
	email, historyID := m.Email, m.HistoryId
	we, err := p.temporalClient.ExecuteWorkflow(
		ctx,
		tc.StartWorkflowOptions{
			// Deterministic ID: duplicate pub/sub deliveries of the same historyId
			// dedupe at Temporal, surviving process restarts.
			ID:        fmt.Sprintf("email-to-txn-%s-%d", email, historyID),
			TaskQueue: sharedModel.PennywiseTaskQueue,
			// A redelivery may retry a FAILED run but must not rerun a completed one.
			WorkflowIDReusePolicy: enums.WORKFLOW_ID_REUSE_POLICY_ALLOW_DUPLICATE_FAILED_ONLY,
			// A concurrent duplicate attaches to the running execution instead of erroring.
			WorkflowIDConflictPolicy: enums.WORKFLOW_ID_CONFLICT_POLICY_USE_EXISTING,
		},
		sharedModel.EmailToTransactionWorkflowName,
		sharedModel.EmailToTransactionWorflowInput{
			Email:     email,
			HistoryId: historyID,
		},
	)
	if err != nil {
		var alreadyStarted *serviceerror.WorkflowExecutionAlreadyStarted
		if errors.As(err, &alreadyStarted) {
			return true
		}
		log.Error("error starting workflow", "error", err)
		return false
	}
	log.Info("workflow started", "workflowId", we.GetID(), "runId", we.GetRunID())
	return true
}

func connectToTemporal(ctx context.Context, cfg config.Config) (tc.Client, error) {
	logger.Logger(ctx).Info("temporal", "host", cfg.TemporalServerHost, "port", cfg.TemporalServerPort)
	c, err := tc.Dial(tc.Options{
		HostPort:           cfg.TemporalServerHost + ":" + cfg.TemporalServerPort,
		Logger:             logger.Logger(ctx),
		ContextPropagators: sharedTemporal.ContextPropagators(),
	})
	if err != nil {
		return nil, err
	}
	logger.Logger(ctx).Info("connected to temporal")
	return c, nil
}

func PullMessages(ctx context.Context) {
	config := config.LoadConfig()

	projectId := config.ProjectID
	subName := config.SubscriptionName
	client, err := pubsub.NewClient(
		ctx,
		projectId,
		option.WithCredentialsJSON([]byte(config.GoogleApplicationCredentialsJson)),
	)
	if err != nil {
		logger.Fatal("failed to create pubsub client", "error", err)
	}
	defer client.Close()

	sub := client.Subscription(subName)
	ok, err := sub.Exists(ctx)
	if err != nil {
		logger.Fatal("failed to check if sub exists", "error", err)
	}
	if !ok {
		logger.Fatal("sub does not exist", "sub", subName)
	}

	tc, err := connectToTemporal(ctx, *config)
	if err != nil {
		logger.Fatal("Unable to connect to Temporal", "error", err)
	}

	httpTransport := httpclient.NewHttpTransport(config.CipherServiceURL)
	cipherClient := transport.NewClient("cipher", httpTransport)

	w := worker.New(tc, sharedModel.GmailActivitiesTaskQueue, worker.Options{
		UseBuildIDForVersioning: false,
		BackgroundActivityContext: utils.WithInternalAuthToken(
			utils.WithLocalService(context.Background(), "gmail-pubsub"),
			config.InternalAuthToken,
		),
	})
	w.RegisterActivity(&temporal.GmailActivities{
		Auth:   auth.NewService(config),
		Gmail:  gmail.NewService(),
		Parser: parser.NewEmailParser(),
		Cipher: c.NewCipherClient(cipherClient),
	})
	w.RegisterActivity(&temporal.WatchGmailActivity{Gmail: gmail.NewService()})

	go func() {
		if err := w.Run(worker.InterruptCh()); err != nil {
			logger.Fatal("Temporal activity worker failed", "error", err)
		}
	}()

	processor := EventProcessor{temporalClient: tc, internalToken: config.InternalAuthToken}
	err = sub.Receive(ctx, func(ctx context.Context, msg *pubsub.Message) {
		if processor.handle(ctx, msg.Data) {
			msg.Ack()
		} else {
			msg.Nack()
		}
	})
	if err != nil && ctx.Err() == nil {
		logger.Logger(ctx).Error("Gmail subscription stopped", "error", err)
	}
}
