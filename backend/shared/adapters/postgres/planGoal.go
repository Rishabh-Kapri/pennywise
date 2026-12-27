package postgres

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type planGoalRepo struct{ BaseRepository }

func NewPlanGoalRepository(pool *pgxpool.Pool) repository.PlanGoalRepository {
	return &planGoalRepo{BaseRepository: NewBaseRepository(pool)}
}

func (r *planGoalRepo) PlanGoals(ctx context.Context, b uuid.UUID) ([]model.PlanGoal, error) {
	return queryValue[[]model.PlanGoal](ctx, r, `SELECT coalesce(jsonb_agg(jsonb_build_object('id',g.id,'name',g.name,'kind',g.kind,'deadline',g.deadline,'months',g.months,
  'scope',g.scope,'loanId',g.loan_id,'startMonth',g.start_month,
  'expenses',(SELECT coalesce(jsonb_agg(c.category_id),'[]') FROM plan_goal_categories c JOIN categories x ON x.id=c.category_id AND NOT x.deleted WHERE c.goal_id=g.id AND c.role='expense'),
  'funds',(SELECT coalesce(jsonb_agg(jsonb_build_object('categoryId',c.category_id,'target',c.target,
    'spent',(SELECT coalesce(-sum(f.activity),0) FROM category_flows f WHERE f.budget_id=$1 AND f.category_id=c.category_id AND f.month>=g.start_month)) ORDER BY x.name),'[]')
   FROM plan_goal_categories c JOIN categories x ON x.id=c.category_id AND NOT x.deleted WHERE c.goal_id=g.id AND c.role='fund')) ORDER BY g.deadline NULLS LAST,g.created_at),'[]')
 FROM plan_goals g WHERE g.budget_id=$1`, b)
}

func (r *planGoalRepo) SavePlanGoal(ctx context.Context, op model.AuditOperation, g model.PlanGoal, create bool) error {
	action, sql := "UPDATE", `UPDATE plan_goals SET name=$3,deadline=nullif($5,''),months=nullif($6,0),scope=nullif($7,''),loan_id=$8,start_month=$9,updated_at=now()
 WHERE id=$1 AND budget_id=$2 AND kind=$4 AND ($8::uuid IS NULL OR EXISTS (SELECT FROM accounts a JOIN loan_metadata m ON m.account_id=a.id AND NOT m.deleted WHERE a.id=$8 AND a.budget_id=$2 AND NOT a.deleted))`
	if create {
		action, sql = "CREATE", `INSERT INTO plan_goals(id,budget_id,name,kind,deadline,months,scope,loan_id,start_month)
 SELECT $1,$2,$3,$4,nullif($5,''),nullif($6::smallint,0),nullif($7,''),$8::uuid,$9 WHERE $8::uuid IS NULL OR EXISTS (SELECT FROM accounts a JOIN loan_metadata m ON m.account_id=a.id AND NOT m.deleted WHERE a.id=$8 AND a.budget_id=$2 AND NOT a.deleted)`
	}
	err := r.execOne(ctx, notFoundError("goal or loan"), sql,
		g.ID, op.BudgetID, g.Name, g.Kind, g.Deadline, g.Months, g.Scope, g.LoanID, g.StartMonth)
	if err != nil {
		return err
	}
	if err := r.exec(ctx, `DELETE FROM plan_goal_categories WHERE goal_id=$1`, g.ID); err != nil {
		return err
	}
	funds, targets := []uuid.UUID{}, []float64{}
	for _, f := range g.Funds {
		funds, targets = append(funds, f.CategoryID), append(targets, f.Target)
	}
	tag, err := r.Executor(ctx).Exec(ctx, `INSERT INTO plan_goal_categories(goal_id,category_id,role,target)
 SELECT $1,x.id,x.role,nullif(x.target,0) FROM (SELECT id,'fund' AS role,target FROM unnest($3::uuid[],$4::numeric[]) f(id,target)
  UNION ALL SELECT id,'expense',0 FROM unnest($5::uuid[]) e(id)) x JOIN categories c ON c.id=x.id AND c.budget_id=$2 AND NOT c.deleted AND NOT c.is_system`,
		g.ID, op.BudgetID, funds, targets, g.Expenses)
	if isUniqueViolation(err) {
		return repository.ErrAuditConflict
	}
	if err != nil {
		return err
	}
	if int(tag.RowsAffected()) != len(g.Funds)+len(g.Expenses) {
		return notFoundError("category")
	}
	return r.recordChange(ctx, op, "plan_goal", g.ID, 1, action, map[string]any{"name": setTo(g.Name)})
}

func (r *planGoalRepo) DeletePlanGoal(ctx context.Context, op model.AuditOperation, id uuid.UUID) error {
	name, err := queryValue[string](ctx, r, `DELETE FROM plan_goals WHERE id=$1 AND budget_id=$2 RETURNING name`, id, op.BudgetID)
	if err != nil {
		return err
	}
	return r.recordChange(ctx, op, "plan_goal", id, 1, "DELETE",
		map[string]any{"name": map[string]any{"type": "set", "from": name, "to": nil}})
}

func (r *planGoalRepo) LogTargets(ctx context.Context, op model.AuditOperation, g model.PlanGoal, targets string) error {
	return r.recordChange(ctx, op, "plan_goal", g.ID, 1, "UPDATE", map[string]any{
		"name":    map[string]any{"type": "set", "from": g.Name, "to": g.Name},
		"targets": setTo(targets),
	})
}
