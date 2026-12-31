package postgres

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type assetValuationRepo struct{ BaseRepository }

func NewAssetValuationRepository(pool *pgxpool.Pool) repository.AssetValuationRepository {
	return &assetValuationRepo{BaseRepository: NewBaseRepository(pool)}
}

func (r *assetValuationRepo) Valuations(ctx context.Context, b, account uuid.UUID) ([]model.AssetValuation, error) {
	return queryValue[[]model.AssetValuation](ctx, r, `
 SELECT coalesce(jsonb_agg(jsonb_build_object('asOf',v.as_of,'value',v.value,'change',g.amount,
 'moneyIn',coalesce((SELECT sum(l.amount) FROM account_ledger l WHERE l.budget_id=$1 AND l.account_id=$2 AND l.date<=v.as_of::text),0)
 ) ORDER BY v.as_of DESC),'[]')
 FROM asset_valuations v JOIN asset_revaluations g ON g.account_id=v.account_id AND g.date=v.as_of::text
 WHERE v.budget_id=$1 AND v.account_id=$2`, b, account)
}

func (r *assetValuationRepo) SaveValuation(ctx context.Context, op model.AuditOperation, account uuid.UUID, asOf string, value *float64) error {
	changed, err := r.execChanged(ctx, `WITH asset AS (
 SELECT a.id,(SELECT value FROM asset_valuations WHERE account_id=a.id AND as_of=$3::text::date) AS old
 FROM accounts a WHERE a.budget_id=$1 AND a.id=$2 AND a.type='asset' AND NOT a.deleted AND NOT a.closed FOR UPDATE
 ), saved AS (
 INSERT INTO asset_valuations(account_id,budget_id,as_of,value) SELECT id,$1,$3::text::date,$4 FROM asset WHERE $4::numeric IS NOT NULL
 ON CONFLICT (account_id,as_of) DO UPDATE SET value=excluded.value,updated_at=now() RETURNING account_id
 ), gone AS (
 DELETE FROM asset_valuations WHERE $4::numeric IS NULL AND as_of=$3::text::date AND account_id IN (SELECT id FROM asset) RETURNING account_id
 )
 INSERT INTO audit_history(budget_id,operation_id,entity_type,entity_id,entity_version,action,changes)
 SELECT $1,$5,'asset_valuation',account_id,1,CASE WHEN $4::numeric IS NULL THEN 'DELETE' WHEN old IS NULL THEN 'CREATE' ELSE 'UPDATE' END,
 jsonb_build_object('value',jsonb_build_object('type','set','from',old,'to',$4::numeric),'as_of',jsonb_build_object('type','set','to',$3::text))
 FROM (SELECT * FROM saved UNION ALL SELECT * FROM gone) x JOIN asset ON asset.id=x.account_id`,
		op.BudgetID, account, asOf, value, op.ID,
	)
	if err != nil || changed {
		return err
	}
	closed, err := queryValue[bool](ctx, r, `SELECT EXISTS (
		SELECT FROM accounts WHERE budget_id=$1 AND id=$2 AND type='asset' AND NOT deleted AND closed
	)`, op.BudgetID, account)
	if err != nil {
		return err
	}
	if closed {
		return repository.ErrAssetClosed
	}
	return notFoundError("asset valuation")
}
