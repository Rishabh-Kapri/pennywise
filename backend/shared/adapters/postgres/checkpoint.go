package postgres

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
)

func (r *auditRepo) Checkpoint(ctx context.Context, budget uuid.UUID, c *model.Checkpoint) error {
	return r.Executor(ctx).QueryRow(ctx, `
 SELECT coalesce((SELECT sum(amount) FROM transactions WHERE budget_id=$1 AND account_id=$2
 AND NOT deleted AND status<>'REJECTED' AND date::date<=$3::text::date),0),
 coalesce((SELECT max(cutoff)::text FROM valid_balance_checkpoints WHERE budget_id=$1 AND account_id=$2),''),
 EXISTS(SELECT FROM valid_balance_checkpoints WHERE budget_id=$1 AND account_id=$2 AND statement_id=$4
 AND section_index=$5 AND statement_version=$6 AND cutoff=$3::text::date AND balance=$7)
 FROM accounts WHERE budget_id=$1 AND id=$2 AND NOT deleted`, budget, c.AccountID, c.Cutoff, c.StatementID, c.Section, c.Version, c.Expected).Scan(&c.Actual, &c.Latest, &c.Verified)
}

func (r *auditRepo) Verify(ctx context.Context, op model.AuditOperation, c model.Checkpoint) error {
	tag, err := r.Executor(ctx).Exec(ctx, `
 WITH saved AS (
 INSERT INTO balance_checkpoints(budget_id,account_id,statement_id,section_index,statement_version,cutoff,balance,verified_by)
 SELECT $1,$2,i.id,$4,i.version,$6::text::date,$7::numeric,$8
 FROM statement_imports i JOIN accounts a ON a.budget_id=i.budget_id AND a.id=$2 AND NOT a.deleted
 WHERE i.budget_id=$1 AND i.id=$3 AND i.status='ready' AND NOT i.deleted AND i.version=$5
 AND (SELECT coalesce(sum(amount),0) FROM transactions WHERE budget_id=$1 AND account_id=$2
 AND NOT deleted AND status<>'REJECTED' AND date::date<=$6::text::date)=$7::numeric
 ON CONFLICT DO NOTHING RETURNING *
 )
 INSERT INTO audit_history(budget_id,operation_id,entity_type,entity_id,entity_version,action,changes)
 SELECT budget_id,$9,'balance_checkpoints',id,1,'CREATE',
 jsonb_build_object('balance',jsonb_build_object('type','set','from',null,'to',balance),
 'cutoff',jsonb_build_object('type','set','from',null,'to',cutoff))
 FROM saved`, op.BudgetID, c.AccountID, c.StatementID, c.Section, c.Version, c.Cutoff, c.Expected, op.UserID, op.ID)
	if err == nil && tag.RowsAffected() != 1 {
		return repository.ErrAuditConflict
	}
	return err
}
