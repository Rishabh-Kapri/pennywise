package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

// mailSync records how reading each mailbox is going.
type mailSync struct {
	BaseRepository
	mailboxes mailboxes
}

// ListWatchesExpiring implements [repository.MailConnectionRepository]. Connections
// waiting for the user to reconnect are left out, as their credentials can't
// renew a watch, and so are paused ones, which have none to renew.
func (r *mailSync) ListWatchesExpiring(
	ctx context.Context,
	before time.Time,
) ([]model.MailConnection, error) {
	return r.mailboxes.list(ctx, "list expiring watches", `
		SELECT `+mailConnectionColumns+` FROM mail_connections
		WHERE deleted_at IS NULL
			AND budget_ids <> '{}'
			AND status <> 'needs_reconnect'
			AND paused_at IS NULL
			AND (watch_expires_at IS NULL OR watch_expires_at < $1)
		ORDER BY watch_expires_at NULLS FIRST`, before)
}

// SaveWatch implements [repository.MailConnectionRepository].
func (r *mailSync) SaveWatch(ctx context.Context, id uuid.UUID, cursor string, expiresAt time.Time, resumedAt *time.Time) error {
	return r.update(ctx, "save watch", id, `
        sync_cursor = CASE WHEN  (sync_cursor = '' AND paused_at IS NULL AND status <> 'needs_reconnect')
                                OR (paused_at IS NOT NULL AND $4::timestamptz IS NOT NULL)
                           THEN $2 ELSE sync_cursor END,
        last_sync_at = CASE WHEN paused_at IS NOT NULL THEN COALESCE($4,last_sync_at) ELSE last_sync_at END,
        watch_expires_at = GREATEST(watch_expires_at,$3)`, cursor, expiresAt, resumedAt)
}

// SaveSync implements [repository.MailConnectionRepository].
func (r *mailSync) SaveSync(ctx context.Context, id uuid.UUID, cp repository.MailCheckpoint) error {
	saved, err := r.execChanged(ctx, `
        UPDATE mail_connections SET
            sync_cursor = $3, last_sync_at = $4, watch_expires_at = GREATEST(watch_expires_at, $5),
            status = 'active', last_error = NULL, updated_at = now()
        WHERE id = $1 AND deleted_at IS NULL AND paused_at IS NULL AND sync_cursor = $2`,
		id, cp.Previous, cp.Cursor, cp.StartedAt, cp.WatchExpiry)
	if err != nil {
		return errs.Wrap(errs.CodeConnectionUpdateFailed, "save sync", err)
	}
	if !saved {
		if _, err := r.mailboxes.GetByID(ctx, id); err != nil {
			return err
		}
		return errs.New(errs.CodeConnectionUpdateFailed, "mailbox moved during sync; retry from current cursor")
	}
	return nil
}

// SaveFailure implements [repository.MailConnectionRepository].
func (r *mailSync) SaveFailure(
	ctx context.Context,
	id uuid.UUID,
	status model.MailConnectionStatus,
	lastError string,
) error {
	// A permanent watch failure on resume clears paused_at in a later
	// step. Keep the pending reset in the cursor across that transition.
	return r.update(ctx, "save failure", id, `
		status = $2, last_error = NULLIF($3, ''),
		sync_cursor = CASE WHEN paused_at IS NOT NULL THEN '' ELSE sync_cursor END`, string(status), lastError)
}

// update applies set to one live connection; set may use $2 onward.
func (r *mailSync) update(ctx context.Context, action string, id uuid.UUID, set string, args ...any) error {
	changed, err := r.execChanged(ctx,
		`UPDATE mail_connections SET `+set+`, updated_at = now() WHERE id = $1 AND deleted_at IS NULL`,
		append([]any{id}, args...)...)
	if err != nil {
		return errs.Wrap(errs.CodeConnectionUpdateFailed, action, err, errs.WithDetail("connection_id", id))
	}
	if !changed {
		return errs.NewWith(errs.CodeConnectionNotFound, action+": connection not found",
			errs.WithDetail("connection_id", id))
	}
	return nil
}
