package postgres

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type alertRepo struct{ BaseRepository }

func NewAlertRepository(pool *pgxpool.Pool) repository.AlertRepository {
	return &alertRepo{BaseRepository: NewBaseRepository(pool)}
}

func (r *alertRepo) SyncAlerts(ctx context.Context, b uuid.UUID, current []model.Alert) error {
	keys, kinds, titles, bodies, users := []string{}, []string{}, []string{}, []string{}, []*uuid.UUID{}
	for _, a := range current {
		keys, kinds, titles, bodies, users = append(keys, a.Key), append(kinds, a.Kind), append(titles, a.Title), append(bodies, a.Body), append(users, a.UserID)
	}
	return r.InTx(ctx, func(ctx context.Context) error {
		_, err := r.Executor(ctx).Exec(ctx, `INSERT INTO alerts(budget_id,key,kind,title,body,user_id)
 SELECT $1,* FROM unnest($2::text[],$3::text[],$4::text[],$5::text[],$6::uuid[]) ORDER BY 2
 ON CONFLICT (budget_id,key) DO UPDATE SET title=excluded.title,body=excluded.body,resolved_at=NULL
 WHERE (alerts.title,alerts.body) IS DISTINCT FROM (excluded.title,excluded.body) OR alerts.resolved_at IS NOT NULL`,
			b, keys, kinds, titles, bodies, users)
		if err != nil {
			return err
		}
		_, err = r.Executor(ctx).Exec(ctx, `UPDATE alerts SET resolved_at=now() WHERE budget_id=$1 AND resolved_at IS NULL AND key<>ALL($2::text[])`, b, keys)
		return err
	})
}

func (r *alertRepo) ClaimPushes(ctx context.Context, b uuid.UUID) ([]model.Alert, error) {
	rows, err := r.Executor(ctx).Query(ctx, `UPDATE alerts SET pushed_at=now() WHERE budget_id=$1 AND resolved_at IS NULL AND pushed_at IS NULL
 RETURNING id,key,kind,title,body,user_id,created_at`, b)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (model.Alert, error) {
		var a model.Alert
		return a, row.Scan(&a.ID, &a.Key, &a.Kind, &a.Title, &a.Body, &a.UserID, &a.CreatedAt)
	})
}

func (r *alertRepo) Alerts(ctx context.Context, b, user uuid.UUID) ([]model.Alert, error) {
	out := []model.Alert{}
	err := r.Executor(ctx).QueryRow(ctx, `SELECT coalesce(jsonb_agg(jsonb_build_object('id',a.id,'kind',a.kind,'title',a.title,'body',a.body,'createdAt',a.created_at,
  'read',EXISTS (SELECT FROM alert_reads x WHERE x.alert_id=a.id AND x.user_id=$2)) ORDER BY a.created_at DESC,a.id),'[]')
 FROM alerts a WHERE a.budget_id=$1 AND a.resolved_at IS NULL AND (a.user_id IS NULL OR a.user_id=$2)`, b, user).Scan(&out)
	return out, err
}

func (r *alertRepo) ReadAlerts(ctx context.Context, b, user uuid.UUID, id *uuid.UUID) error {
	_, err := r.Executor(ctx).Exec(ctx, `INSERT INTO alert_reads(alert_id,user_id) SELECT id,$2 FROM alerts
 WHERE budget_id=$1 AND resolved_at IS NULL AND (user_id IS NULL OR user_id=$2) AND ($3::uuid IS NULL OR id=$3) ON CONFLICT DO NOTHING`, b, user, id)
	return err
}

func (r *alertRepo) Budgets(ctx context.Context) ([]uuid.UUID, error) {
	rows, err := r.Executor(ctx).Query(ctx, `SELECT id FROM budgets b WHERE NOT deleted AND EXISTS (SELECT FROM budget_members WHERE budget_id=b.id)`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
}

func (r *alertRepo) MailGaps(ctx context.Context, b uuid.UUID) ([]model.MailGap, error) {
	// A failing check is retried, so it only counts after a day.
	rows, err := r.Executor(ctx).Query(ctx, `SELECT c.id,c.connected_by,g.since,c.status='needs_reconnect' FROM mail_connections c
 CROSS JOIN LATERAL (SELECT `+mailGap+` AS since) g WHERE $1=ANY(c.budget_ids) AND c.deleted_at IS NULL AND c.paused_at IS NULL
 AND g.since IS NOT NULL AND (c.status='needs_reconnect' OR g.since<now()-interval '1 day')`, b)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[model.MailGap])
}
