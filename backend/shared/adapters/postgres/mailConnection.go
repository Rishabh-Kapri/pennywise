package postgres

import (
	"context"
	"errors"
	"strings"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

// mail_connections: connected mailboxes for ingest (migration 00014).

const mailConnectionColumns = `id, provider, account, budget_ids, credentials, sync_cursor AS cursor,
	watch_expires_at AS watch_expiry, status, last_sync_at, COALESCE(last_error, '') AS last_error,
	paused_at, created_at, updated_at, connected_by`

type mailConnectionRepo struct {
	mailboxes
	mailSync
}

type mailboxes struct {
	BaseRepository
}

func NewMailConnectionRepository(pool *pgxpool.Pool) repository.MailConnectionRepository {
	base := NewBaseRepository(pool)
	connections := mailboxes{base}
	return &mailConnectionRepo{connections, mailSync{base, connections}}
}

// Upsert implements [repository.MailConnectionRepository]. The ON CONFLICT target
// repeats the partial index's WHERE, or Postgres finds no matching
// constraint.
func (r *mailboxes) Upsert(
	ctx context.Context,
	provider, account string,
	credentials []byte,
	budgetID uuid.UUID,
) (*model.MailConnection, error) {
	provider, account = normalizeMail(provider), normalizeMail(account)
	var user *uuid.UUID
	if u, err := utils.UserIDFromContext(ctx); err == nil {
		user = &u
	}
	var c *model.MailConnection
	err := r.InTx(ctx, func(ctx context.Context) error {
		if user != nil {
			err := r.execOne(ctx, errs.New(errs.CodeBudgetForbidden, "mailbox belongs to another member"),
				`INSERT INTO mailbox_links(budget_id,account,user_id)
 SELECT budget_id,$2,user_id FROM budget_members WHERE budget_id=$1 AND user_id=$3 AND role IN ('owner','editor') FOR UPDATE
 ON CONFLICT(budget_id,account) DO UPDATE SET user_id=excluded.user_id WHERE mailbox_links.user_id=excluded.user_id`, budgetID, account, user)
			if err != nil {
				return err
			}

		}
		var err error
		c, err = queryOne(ctx, r, byName[model.MailConnection], `
		INSERT INTO mail_connections (provider, account, credentials, budget_ids,connected_by)
 VALUES ($1,$2,$3,ARRAY[$4::uuid],$5)
		ON CONFLICT (provider, account) WHERE deleted_at IS NULL DO UPDATE SET
			credentials = EXCLUDED.credentials,
			budget_ids = CASE
				WHEN $4::uuid = ANY(mail_connections.budget_ids) THEN mail_connections.budget_ids
				ELSE array_append(mail_connections.budget_ids, $4::uuid)
			END,
			status = 'active',
			last_error = NULL,
			sync_cursor = CASE WHEN mail_connections.paused_at IS NULL THEN mail_connections.sync_cursor ELSE '' END,
			last_sync_at = CASE WHEN mail_connections.paused_at IS NOT NULL OR mail_connections.sync_cursor = ''
				THEN now() ELSE mail_connections.last_sync_at END,
			paused_at = NULL,
			updated_at = now() WHERE mail_connections.connected_by IS NOT DISTINCT FROM excluded.connected_by
 RETURNING `+mailConnectionColumns,
			provider, account, credentials, budgetID, user)
		return err
	})
	if err != nil {
		return nil, errs.Wrap(errs.CodeConnectionUpdateFailed, "upsert connection", err,
			errs.WithDetails(map[string]any{"provider": provider, "budget_id": budgetID}))
	}
	return c, nil
}

// GetByID implements [repository.MailConnectionRepository].
func (r *mailboxes) GetByID(ctx context.Context, id uuid.UUID) (*model.MailConnection, error) {
	return r.one(ctx, "get connection", errs.WithDetail("connection_id", id),
		`SELECT `+mailConnectionColumns+` FROM mail_connections WHERE id = $1 AND deleted_at IS NULL`, id)
}

// GetByAccount implements [repository.MailConnectionRepository].
func (r *mailboxes) GetByAccount(
	ctx context.Context,
	provider, account string,
) (*model.MailConnection, error) {
	provider = normalizeMail(provider)
	// The account (an email address) stays out of the error details.
	return r.one(ctx, "get connection by account", errs.WithDetail("provider", provider), `
		SELECT `+mailConnectionColumns+` FROM mail_connections
		WHERE provider = $1 AND account = $2 AND deleted_at IS NULL`,
		provider, normalizeMail(account))
}

// ListByBudget implements [repository.MailConnectionRepository].
func (r *mailboxes) ListByBudget(ctx context.Context, budgetID uuid.UUID) ([]model.MailConnection, error) {
	return r.list(ctx, "list connections by budget", `
		SELECT `+mailConnectionColumns+` FROM mail_connections
		WHERE $1 = ANY(budget_ids) AND deleted_at IS NULL
		ORDER BY created_at`, budgetID)
}

// DetachBudget implements [repository.MailConnectionRepository].
func (r *mailboxes) DetachBudget(ctx context.Context, id, budgetID uuid.UUID) (*model.MailConnection, error) {
	details := errs.WithDetails(map[string]any{"connection_id": id, "budget_id": budgetID})
	return r.one(ctx, "detach budget", details, `
		UPDATE mail_connections
		SET budget_ids = array_remove(budget_ids, $2::uuid),
			credentials = CASE
				WHEN cardinality(array_remove(budget_ids, $2::uuid)) = 0 THEN ''::bytea
				ELSE credentials
			END,
			deleted_at = CASE
				WHEN cardinality(array_remove(budget_ids, $2::uuid)) = 0 THEN now()
				ELSE deleted_at
			END,
			updated_at = now()
		WHERE id = $1 AND deleted_at IS NULL
		RETURNING `+mailConnectionColumns, id, budgetID)
}

// SetPaused implements [repository.MailConnectionRepository].
func (r *mailboxes) SetPaused(ctx context.Context, id uuid.UUID, paused bool) (*model.MailConnection, error) {
	return r.one(ctx, "set paused", errs.WithDetail("connection_id", id), `
		UPDATE mail_connections
		SET paused_at = CASE WHEN $2 THEN now() END, updated_at = now()
		WHERE id = $1 AND deleted_at IS NULL
		RETURNING `+mailConnectionColumns, id, paused)
}

func (r *mailboxes) list(
	ctx context.Context,
	action, sql string,
	args ...any,
) ([]model.MailConnection, error) {
	all, err := queryAll(ctx, r, byName[model.MailConnection], sql, args...)
	if err != nil {
		return nil, errs.Wrap(errs.CodeConnectionLookupFailed, action, err)
	}
	return all, nil
}

// one maps a single-row miss to CONNECTION_NOT_FOUND (still matching
// repository.ErrNotFound through the wrapped cause).
func (r *mailboxes) one(
	ctx context.Context,
	action string,
	details errs.Option,
	sql string,
	args ...any,
) (*model.MailConnection, error) {
	c, err := queryOne(ctx, r, byName[model.MailConnection], sql, args...)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errs.Wrap(errs.CodeConnectionNotFound, action+": connection not found", err, details)
	}
	if err != nil {
		return nil, errs.Wrap(errs.CodeConnectionLookupFailed, action, err, details)
	}
	return c, nil
}

func normalizeMail(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}
