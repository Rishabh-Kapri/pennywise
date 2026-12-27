package service

import (
	"context"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/ingest/internal/ports"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

// ConnectionService manages which mailboxes feed a budget.
type ConnectionService struct {
	Connections repository.MailConnectionRepository
	Providers   MailProviders
	Watches     *WatchService
	Syncs       *SyncRequests
}

// Connect attaches the mailbox behind a consent grant to budgetID and starts
// watching it from now. Connecting it again replaces its credentials and
// restarts the watch without skipping pending deliveries.
func (s *ConnectionService) Connect(
	ctx context.Context,
	budgetID uuid.UUID,
	providerName string,
	grant ports.ConsentGrant,
) (*model.MailConnection, error) {
	provider, err := s.Providers.For(providerName)
	if err != nil {
		return nil, err
	}
	mailbox, err := provider.Connect(ctx, grant)
	if err != nil {
		return nil, err
	}
	conn, err := s.Connections.Upsert(ctx, providerName, mailbox.Account, mailbox.Credentials, budgetID)
	if err != nil {
		return nil, err
	}

	cursor, expiresAt, err := provider.Watch(ctx, *conn)
	if err != nil {
		recordFailure(ctx, s.Connections, conn.ID, err)
		return nil, err
	}
	if err := s.Watches.saveWatch(ctx, conn, cursor, expiresAt); err != nil {
		return nil, err
	}
	if err := s.Watches.ensureSchedule(ctx, conn.ID); err != nil {
		return nil, err
	}
	// Mail missed while access was gone comes in now, not with the next push.
	if _, err := s.Syncs.check(ctx, conn, "connect-"+uuid.NewString()); err != nil {
		logger.Logger(ctx).Warn("queue sync after connecting failed", "connection_id", conn.ID, "err", err)
	}
	return conn, nil
}

// ListConnections lists the mailboxes feeding budgetID.
func (s *ConnectionService) ListConnections(ctx context.Context, budgetID uuid.UUID) ([]model.MailConnection, error) {
	list, err := s.Connections.ListByBudget(ctx, budgetID)
	return slices.DeleteFunc(list, func(c model.MailConnection) bool { return !ownsConnection(ctx, &c) }), err
}

// Disconnect removes a mailbox from budgetID. A mailbox left with no budgets is
// deleted with its credentials and stops being watched.
func (s *ConnectionService) Disconnect(ctx context.Context, budgetID, connectionID uuid.UUID) error {
	conn, err := connectionFor(ctx, s.Connections, budgetID, connectionID)
	if err != nil {
		return err
	}
	detached, err := s.Connections.DetachBudget(ctx, conn.ID, budgetID)
	if err != nil {
		return err
	}
	if len(detached.BudgetIDs) == 0 {
		s.Watches.stop(ctx, conn)
	}
	return nil
}

// SetPaused pauses or resumes a mailbox, for every budget it feeds. Pausing
// stops the watch. Resuming starts a new one from now, so mail from the pause
// isn't fetched. Asking for the current state changes nothing. A mailbox whose
// access has ended resumes as needing a reconnect.
func (s *ConnectionService) SetPaused(
	ctx context.Context,
	budgetID, connectionID uuid.UUID,
	paused bool,
) (*model.MailConnection, error) {
	conn, err := connectionFor(ctx, s.Connections, budgetID, connectionID)
	if err != nil {
		return nil, err
	}
	if paused == (conn.PausedAt != nil) {
		return conn, nil
	}
	if paused {
		updated, err := s.Connections.SetPaused(ctx, conn.ID, true)
		if err != nil {
			return nil, err
		}
		s.Watches.stop(ctx, conn)
		return updated, nil
	}

	provider, err := s.Providers.For(conn.Provider)
	if err != nil {
		return nil, err
	}
	resumedAt := time.Now().UTC()
	cursor, expiresAt, err := provider.Watch(ctx, *conn)
	if err != nil {
		// Only a failure retrying can't fix resumes the mailbox, in that state.
		if _, err := saveRefusal(ctx, s.Connections, conn.ID, err); err != nil {
			return nil, err
		}
	} else if err := s.Connections.SaveWatch(ctx, conn.ID, cursor, expiresAt, &resumedAt); err != nil {
		return nil, err
	}
	// Before unpausing: once unpaused, a retry returns early and would never
	// get here.
	if err := s.Watches.ensureSchedule(ctx, conn.ID); err != nil {
		return nil, err
	}
	return s.Connections.SetPaused(ctx, conn.ID, false)
}
