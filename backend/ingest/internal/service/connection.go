package service

import (
	"context"
	"slices"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/ingest/internal/ports"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// MailProviders picks the adapter for a connection's provider. The factory's
// registry (factory.MailProviderRegistry) satisfies it.
type MailProviders interface {
	For(provider string) (ports.MailProvider, error)
}

// connectionFor returns a connection budgetID may use. Another budget's mailbox
// reads as missing.
func connectionFor(
	ctx context.Context,
	connections repository.MailConnectionRepository,
	budgetID, id uuid.UUID,
) (*model.MailConnection, error) {
	conn, err := connections.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := requireBudget(ctx, conn, budgetID); err != nil {
		return nil, err
	}
	return conn, nil
}

// ownsConnection reports whether the calling user connected c. A call with no
// user, such as a job's, may use any mailbox.
func ownsConnection(ctx context.Context, c *model.MailConnection) bool {
	user, err := utils.UserIDFromContext(ctx)
	return err != nil || (c.ConnectedBy != nil && *c.ConnectedBy == user)
}

// requireBudget fails unless budgetID is one of conn's budgets. Another
// budget's mailbox reads as missing.
func requireBudget(ctx context.Context, conn *model.MailConnection, budgetID uuid.UUID) error {
	if !ownsConnection(ctx, conn) || !slices.Contains(conn.BudgetIDs, budgetID) {
		return errs.New(errs.CodeConnectionNotFound, "mailbox is not connected to this budget")
	}
	return nil
}

// unusable says why a connection can't be synced or watched right now; ""
// when it can.
func unusable(conn *model.MailConnection) string {
	switch {
	case len(conn.BudgetIDs) == 0:
		return "connection has no budgets"
	case conn.PausedAt != nil:
		return "connection is paused"
	case conn.Status == model.MailConnectionNeedsReconnect:
		return "connection needs reconnecting"
	}
	return ""
}

// failure is what a provider error means for a connection: the status to
// show, and why retrying won't help ("" when it might).
func failure(err error) (status model.MailConnectionStatus, permanent string) {
	switch {
	case errs.HasCode(err, errs.CodeMailAuthFailed):
		return model.MailConnectionNeedsReconnect, "credentials refused; user must reconnect"
	case errs.HasCode(err, errs.CodeMailCursorExpired):
		return model.MailConnectionError, "history cursor expired; mailbox needs a new watch and a backfill"
	case errs.HasCode(err, errs.CodeMailInvalidConnection):
		return model.MailConnectionError, "connection row is unusable (credentials or cursor)"
	}
	return model.MailConnectionError, ""
}

// saveRefusal records an error retrying can't fix and returns why it can't.
// Any other error is returned as it is, unrecorded.
func saveRefusal(
	ctx context.Context,
	connections repository.MailConnectionRepository,
	id uuid.UUID,
	err error,
) (string, error) {
	status, permanent := failure(err)
	if permanent == "" {
		return "", err
	}
	return permanent, connections.SaveFailure(ctx, id, status, err.Error())
}

// recordFailure writes err to the connection, best effort, and returns
// failure's reason retrying won't help.
func recordFailure(
	ctx context.Context,
	connections repository.MailConnectionRepository,
	id uuid.UUID,
	err error,
) string {
	status, permanent := failure(err)
	if saveErr := connections.SaveFailure(ctx, id, status, err.Error()); saveErr != nil {
		logger.Logger(ctx).Error("record connection failure", "connection_id", id, "err", saveErr)
	}
	return permanent
}
