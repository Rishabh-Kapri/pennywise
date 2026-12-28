package service

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/ingest/internal/ports"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

// RefetchService reads an email again that ingest already delivered.
type RefetchService struct {
	Connections repository.MailConnectionRepository
	Providers   MailProviders
}

func (s *RefetchService) File(ctx context.Context, budgetID uuid.UUID, req model.MailFileRequest) ([]byte, error) {
	conn, provider, err := s.gmailFor(ctx, budgetID, req.Account)
	if err != nil {
		return nil, err
	}
	data, err := provider.Attachment(ctx, *conn, req.ExternalID, req.FileName, req.Occurrence)
	if err == nil && len(data) > maxStatementBytes {
		return nil, errs.New(errs.CodeIngestInvalidMessage, "file exceeds size limit")
	}
	return data, err
}

// gmailFor is the budget's working Gmail connection for account.
func (s *RefetchService) gmailFor(ctx context.Context, budgetID uuid.UUID, account string) (*model.MailConnection, ports.MailProvider, error) {
	conn, err := s.Connections.GetByAccount(ctx, ports.ProviderGmail, strings.ToLower(account))
	if err != nil {
		return nil, nil, err
	}
	if err := requireBudget(ctx, conn, budgetID); err != nil {
		return nil, nil, err
	}
	if why := unusable(conn); why != "" {
		return nil, nil, errs.New(errs.CodeIngestInvalidMessage, "%s", why)
	}
	provider, err := s.Providers.For(ports.ProviderGmail)
	return conn, provider, err
}

// RefetchGmail reads only the saved message. Review owns the new run and queue key.
func (s *RefetchService) RefetchGmail(ctx context.Context, budgetID uuid.UUID, account, externalID string) (model.ReceivedMessage, error) {
	var empty model.ReceivedMessage
	conn, provider, err := s.gmailFor(ctx, budgetID, account)
	if err != nil {
		return empty, err
	}
	msgs, err := provider.Fetch(ctx, *conn, []string{externalID})
	if err != nil {
		return empty, err
	}
	if len(msgs) != 1 || msgs[0].ExternalID != externalID || msgs[0].MailAccount != account || msgs[0].Provider != ports.ProviderGmail || msgs[0].Source != model.MessageSourceEmail {
		return empty, errs.New(errs.CodeIngestInvalidMessage, "original Gmail message unavailable")
	}
	return prepareMessage([]uuid.UUID{budgetID}, msgs[0])
}
