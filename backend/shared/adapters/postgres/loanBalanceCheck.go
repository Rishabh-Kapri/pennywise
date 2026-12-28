package postgres

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
)

type loanBalanceCheckRepo struct {
	BaseRepository
}

func (r *loanBalanceCheckRepo) BalanceChecks(ctx context.Context, b, account uuid.UUID) ([]model.LoanBalanceCheck, error) {
	return queryValue[[]model.LoanBalanceCheck](ctx, r, `SELECT coalesce(jsonb_agg(jsonb_build_object('asOf',c.as_of,'outstanding',c.outstanding) ORDER BY c.as_of DESC),'[]')
 FROM loan_balance_checks c JOIN accounts a ON a.id=c.account_id AND a.budget_id=$1 AND NOT a.deleted WHERE c.account_id=$2`, b, account)
}

func (r *loanBalanceCheckRepo) SaveBalanceCheck(ctx context.Context, op model.AuditOperation, account uuid.UUID, asOf string, outstanding *float64) error {
	return r.execOne(ctx, notFoundError("loan balance check"), `WITH loan AS (
 SELECT lm.account_id FROM loan_metadata lm JOIN accounts a ON a.id=lm.account_id
 WHERE lm.account_id=$2 AND a.budget_id=$1 AND NOT a.deleted AND lm.loan_start_date<=$3
 ), saved AS (
 INSERT INTO loan_balance_checks(account_id,as_of,outstanding) SELECT account_id,$3::text::date,$4 FROM loan WHERE $4::numeric IS NOT NULL
 ON CONFLICT (account_id,as_of) DO UPDATE SET outstanding=excluded.outstanding RETURNING account_id
 ), gone AS (
 DELETE FROM loan_balance_checks WHERE $4::numeric IS NULL AND as_of=$3::text::date AND account_id IN (SELECT account_id FROM loan) RETURNING account_id
 )
 INSERT INTO audit_history(budget_id,operation_id,entity_type,entity_id,entity_version,action,changes)
 SELECT $1,$5,'loan_balance_check',account_id,1,CASE WHEN $4::numeric IS NULL THEN 'DELETE' ELSE 'CREATE' END,
 jsonb_build_object('outstanding',jsonb_build_object('type','set','to',$4::numeric),'effective_on',jsonb_build_object('type','set','to',$3::text))
 FROM (SELECT * FROM saved UNION ALL SELECT * FROM gone) x`, op.BudgetID, account, asOf, outstanding, op.ID)
}
