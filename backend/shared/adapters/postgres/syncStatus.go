package postgres

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type syncStatusRepo struct{ BaseRepository }

func NewSyncStatusRepository(pool *pgxpool.Pool) repository.SyncStatusRepository {
	return &syncStatusRepo{BaseRepository: NewBaseRepository(pool)}
}

// mailGap is when a mail_connections row c stopped being read, or null while
// it's fine. A healthy mailbox is checked daily, so two quiet days mean pushes
// and the daily check both stopped.
const mailGap = `CASE WHEN c.paused_at IS NOT NULL THEN least(c.paused_at,coalesce(CASE WHEN c.status<>'active' THEN c.last_sync_at END,c.paused_at))
 WHEN c.status<>'active' OR coalesce(c.last_sync_at,c.created_at)<now()-interval '2 days' THEN coalesce(c.last_sync_at,c.created_at) END`

func (r *syncStatusRepo) SyncStatus(ctx context.Context, b, user uuid.UUID) (model.SyncStatus, error) {
	var out model.SyncStatus
	err := r.Executor(ctx).QueryRow(ctx, `WITH mailbox AS (
  SELECT c.id,c.account,c.connected_by,`+mailGap+` AS gap FROM mail_connections c WHERE $1=ANY(c.budget_ids) AND c.deleted_at IS NULL
 ), imported AS (
  SELECT mail_account,max(reported_at) AS at FROM inbound_messages WHERE budget_id=$1 AND outcome='transaction_created' GROUP BY mail_account
 )
 SELECT jsonb_build_object('connected',EXISTS (SELECT FROM mailbox),'incompleteSince',(SELECT min(gap) FROM mailbox),
  'lastImportAt',(SELECT max(at) FROM imported),
  'failed',(SELECT count(*) FROM jobs WHERE budget_id=$1 AND status='dead' AND deleted_at IS NULL AND completed_at>now()-interval '30 days'),
  'mailboxes',(SELECT coalesce(jsonb_agg(jsonb_build_object('id',m.id,'lastImportAt',i.at)),'[]') FROM mailbox m LEFT JOIN imported i ON i.mail_account=m.account WHERE m.connected_by=$2))`,
		b, user).Scan(&out)
	return out, err
}
