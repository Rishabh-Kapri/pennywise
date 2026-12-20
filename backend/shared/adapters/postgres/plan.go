package postgres

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
)

// Serialize assignment decisions within a budget, including the first capture.
func (r *auditRepo) lockPlan(ctx context.Context, budget uuid.UUID) error {
	_, err := r.Executor(ctx).Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1::text,45))", budget.String())
	return err
}

// Inspect net funding after all legs. Moving money between categories cannot
// create a baseline, even if Ready to Assign was already zero.
func (r *auditRepo) captureFunded(ctx context.Context, op model.AuditOperation) error {
	var month *string
	err := r.Executor(ctx).QueryRow(ctx, `
 WITH funding AS (
 SELECT month,sum(coalesce((changes->'budgeted'->>'delta')::numeric,
   (changes->'budgeted'->>'to')::numeric-coalesce((changes->'budgeted'->>'from')::numeric,0))) AS net
 FROM audit_history WHERE operation_id=$1 AND budget_id=$2 AND entity_type='monthly_budgets' GROUP BY month
 )
 SELECT max(month) FROM funding WHERE net>0 AND NOT EXISTS
 (SELECT FROM monthly_plans p WHERE p.budget_id=$2 AND p.month=funding.month)
 AND (SELECT sum(f.budgeted+f.activity) FROM category_flows f JOIN budgets b ON b.id=f.budget_id
 WHERE f.budget_id=$2 AND f.category_id=(b.metadata->>'inflowCategoryId')::uuid)=0`, op.ID, op.BudgetID).Scan(&month)
	if err != nil || month == nil {
		return err
	}
	return r.SavePlan(ctx, op, *month, 0, false)
}

func (r *auditRepo) SavePlan(ctx context.Context, op model.AuditOperation, month string, revision int64, manual bool) error {
	if err := r.lockPlan(ctx, op.BudgetID); err != nil {
		return err
	}
	tag, err := r.Executor(ctx).Exec(ctx, `
 WITH saved AS (
 INSERT INTO monthly_plans(budget_id,month,revision,captured_by,manual,assignments)
 SELECT $1,$2,$3::bigint+1,$4,$5,coalesce((
 SELECT jsonb_object_agg(c.id,jsonb_build_object('name',c.name,'amount',coalesce(m.budgeted,0)))
 FROM categories c JOIN budgets b ON b.id=c.budget_id
 LEFT JOIN monthly_budgets m ON m.budget_id=c.budget_id AND m.category_id=c.id AND m.month=$2
 WHERE c.budget_id=$1 AND NOT c.deleted AND c.id IS DISTINCT FROM (b.metadata->>'inflowCategoryId')::uuid
 ),'{}'::jsonb)
 WHERE $3=(SELECT coalesce(max(revision),0) FROM monthly_plans WHERE budget_id=$1 AND month=$2)
 RETURNING *
 )
 INSERT INTO audit_history(budget_id,operation_id,entity_type,entity_id,entity_version,action,month,changes)
 SELECT budget_id,$6,'monthly_plans',id,revision,'CREATE',month,
 jsonb_build_object('plan',jsonb_build_object('type','set','from',null,'to',CASE WHEN manual THEN 'Manual' ELSE 'Automatic' END))
 FROM saved`, op.BudgetID, month, revision, op.UserID, manual, op.ID)
	if err == nil && tag.RowsAffected() != 1 {
		return repository.ErrAuditConflict
	}
	return err
}

func (r *auditRepo) Plan(ctx context.Context, budget uuid.UUID, month string) (model.MonthlyPlan, error) {
	var p model.MonthlyPlan
	err := r.Executor(ctx).QueryRow(ctx, `
 WITH plan AS (SELECT * FROM monthly_plans WHERE budget_id=$1 AND month=$2 ORDER BY revision DESC LIMIT 1),
 flows AS (
 SELECT category_id,coalesce(sum(budgeted+activity) FILTER(WHERE month<$2),0) AS opening,
 coalesce(sum(budgeted) FILTER(WHERE month=$2),0) AS assigned,
 coalesce(sum(activity) FILTER(WHERE month=$2),0) AS activity
 FROM category_flows WHERE budget_id=$1 AND month<=$2 GROUP BY category_id
 ), lines AS (
 SELECT coalesce(p.assignments->c.id::text->>'name',c.name) AS name,
 coalesce((p.assignments->c.id::text->>'amount')::numeric,0) AS original,
 coalesce(f.assigned,0) AS current,coalesce(f.opening,0) AS opening,coalesce(f.activity,0) AS activity
 FROM plan p JOIN categories c ON c.budget_id=p.budget_id JOIN budgets b ON b.id=c.budget_id
 LEFT JOIN flows f ON f.category_id=c.id
 WHERE c.id IS DISTINCT FROM (b.metadata->>'inflowCategoryId')::uuid AND (NOT c.deleted OR p.assignments ? c.id::text)
 )
 SELECT coalesce((SELECT revision FROM plan),0),(SELECT captured_at FROM plan),coalesce((SELECT manual FROM plan),false),
 coalesce((SELECT jsonb_agg(lines ORDER BY name) FROM lines WHERE original<>0 OR current<>0 OR opening<>0 OR activity<>0),'[]')`, budget, month).Scan(&p.Revision, &p.CapturedAt, &p.Manual, &p.Lines)
	return p, err
}
