package service

import (
	"context"
	"time"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/transport"
)

const ingestConnectionsPath = "/api/ingest/connections"

// MailConnection is a mailbox feeding a budget, without its credentials.
type MailConnection struct {
	ID         uuid.UUID  `json:"id"`
	Provider   string     `json:"provider"`
	Account    string     `json:"account"`
	Status     string     `json:"status"`
	LastSyncAt *time.Time `json:"lastSyncAt,omitempty"`
	LastError  string     `json:"lastError,omitempty"`
	PausedAt   *time.Time `json:"pausedAt,omitempty"`
}

// BackfillCandidate is a recent email a user can choose to import.
type BackfillCandidate struct {
	ExternalID string    `json:"externalId"`
	Sender     string    `json:"sender"`
	Subject    string    `json:"subject"`
	ReceivedAt time.Time `json:"receivedAt"`
}

// BackfillResult names the job reading the mailbox.
type BackfillResult struct {
	JobID uuid.UUID `json:"jobId"`
}

// MailConnectionService forwards to ingest, which owns the Gmail adapter and
// the key that seals credentials. The budget comes from ctx and travels in the
// internal headers. Failures carry ingest's status (errs.StatusOf); with no
// ingest configured they return CodeMailNotConfigured.
type MailConnectionService interface {
	List(ctx context.Context) ([]MailConnection, error)
	// Connect turns a Google consent code into a connected mailbox.
	Connect(ctx context.Context, grant MailConsent) (MailConnection, error)
	// SetPaused pauses or resumes a mailbox's sync.
	SetPaused(ctx context.Context, connectionID uuid.UUID, paused bool) (MailConnection, error)
	// Disconnect removes a mailbox from the budget.
	Disconnect(ctx context.Context, connectionID uuid.UUID) error
	// Sync checks a mailbox for new mail now.
	Sync(ctx context.Context, connectionID uuid.UUID) (BackfillResult, error)
	// BackfillCandidates lists a mailbox's recent emails.
	BackfillCandidates(ctx context.Context, connectionID uuid.UUID) ([]BackfillCandidate, error)
	// Backfill imports the chosen candidates.
	Backfill(ctx context.Context, connectionID uuid.UUID, externalIDs []string) (BackfillResult, error)
}

type mailConnectionService struct {
	ingest *transport.Client // nil when INGEST_SERVICE_URL is unset
}

func NewMailConnectionService(ingest *transport.Client) MailConnectionService {
	return &mailConnectionService{ingest: ingest}
}

func (s *mailConnectionService) List(ctx context.Context) ([]MailConnection, error) {
	if s.ingest == nil {
		return nil, errs.New(errs.CodeMailNotConfigured, "INGEST_SERVICE_URL not set")
	}
	return transport.Get[[]MailConnection](ctx, s.ingest, ingestConnectionsPath)
}

// MailConsent is what Google's consent screen handed the client. The web
// popup sends only Code; the Android app (PKCE) also sends the redirect URI it
// used and its code verifier. Ingest exchanges it.
type MailConsent struct {
	Code         string `json:"code"`
	RedirectURI  string `json:"redirectUri,omitempty"`
	CodeVerifier string `json:"codeVerifier,omitempty"`
}

func (s *mailConnectionService) Connect(ctx context.Context, grant MailConsent) (MailConnection, error) {
	if s.ingest == nil {
		return MailConnection{}, errs.New(errs.CodeMailNotConfigured, "INGEST_SERVICE_URL not set")
	}
	return transport.Post[MailConnection](ctx, s.ingest, ingestConnectionsPath, nil, grant)
}

func connectionPath(connectionID uuid.UUID) string {
	return ingestConnectionsPath + "/" + connectionID.String()
}

func backfillPath(connectionID uuid.UUID) string {
	return connectionPath(connectionID) + "/backfill"
}

func (s *mailConnectionService) SetPaused(
	ctx context.Context,
	connectionID uuid.UUID,
	paused bool,
) (MailConnection, error) {
	if s.ingest == nil {
		return MailConnection{}, errs.New(errs.CodeMailNotConfigured, "INGEST_SERVICE_URL not set")
	}
	return transport.Patch[MailConnection](ctx, s.ingest, connectionPath(connectionID), nil,
		map[string]bool{"paused": paused})
}

func (s *mailConnectionService) Disconnect(ctx context.Context, connectionID uuid.UUID) error {
	if s.ingest == nil {
		return errs.New(errs.CodeMailNotConfigured, "INGEST_SERVICE_URL not set")
	}
	return transport.Delete(ctx, s.ingest, connectionPath(connectionID))
}

func (s *mailConnectionService) Sync(ctx context.Context, connectionID uuid.UUID) (BackfillResult, error) {
	if s.ingest == nil {
		return BackfillResult{}, errs.New(errs.CodeMailNotConfigured, "INGEST_SERVICE_URL not set")
	}
	return transport.Post[BackfillResult](ctx, s.ingest, connectionPath(connectionID)+"/sync", nil, struct{}{})
}

func (s *mailConnectionService) BackfillCandidates(
	ctx context.Context,
	connectionID uuid.UUID,
) ([]BackfillCandidate, error) {
	if s.ingest == nil {
		return nil, errs.New(errs.CodeMailNotConfigured, "INGEST_SERVICE_URL not set")
	}
	return transport.Get[[]BackfillCandidate](ctx, s.ingest, backfillPath(connectionID))
}

func (s *mailConnectionService) Backfill(
	ctx context.Context,
	connectionID uuid.UUID,
	externalIDs []string,
) (BackfillResult, error) {
	if s.ingest == nil {
		return BackfillResult{}, errs.New(errs.CodeMailNotConfigured, "INGEST_SERVICE_URL not set")
	}
	return transport.Post[BackfillResult](ctx, s.ingest, backfillPath(connectionID), nil,
		map[string][]string{"externalIds": externalIDs})
}

// GmailRefetch reads one message from a mailbox again.
type GmailRefetch func(ctx context.Context, account, externalID string) (model.ReceivedMessage, error)

func NewGmailRefetch(client *transport.Client) GmailRefetch {
	if client == nil {
		return nil
	}
	return func(ctx context.Context, account, externalID string) (model.ReceivedMessage, error) {
		return transport.Post[model.ReceivedMessage](ctx, client, "/api/ingest/gmail/refetch", nil, map[string]string{"account": account, "externalId": externalID})
	}
}

// NewGmailFile downloads one file of an email from a mailbox of the budget.
func NewGmailFile(client *transport.Client) func(context.Context, model.MailFileRequest) ([]byte, error) {
	return func(ctx context.Context, in model.MailFileRequest) ([]byte, error) {
		if client == nil {
			return nil, errs.New(errs.CodeMailNotConfigured, "INGEST_SERVICE_URL not set")
		}
		return transport.PostBytes(ctx, client, "/api/ingest/gmail/file", in)
	}
}
