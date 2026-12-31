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

func (r *planGoalRepo) PlanGoals(ctx context.Context, b uuid.UUID, today string) ([]model.PlanGoal, error) {
	return queryValue[[]model.PlanGoal](ctx, r, `WITH held AS (
 SELECT h.goal_id,h.account_id,a.name,a.type FROM plan_goal_accounts h JOIN plan_goals g ON g.id=h.goal_id JOIN accounts a ON a.id=h.account_id AND NOT a.deleted WHERE g.budget_id=$1
), moves AS (
 -- Money that came in or left, not an opening balance or a move within the goal.
 SELECT h.account_id,sum(t.amount) FILTER (WHERE left(t.date,7)=left($2,7) AND t.date<=$2) AS moved,
  sum(t.amount) FILTER (WHERE left(t.date,7)<left($2,7) AND left(t.date,7)>=to_char(date_trunc('month',$2::text::date)-interval '3 months','YYYY-MM'))/3 AS pace
 FROM held h JOIN budgets b ON b.id=$1 JOIN transactions t ON t.budget_id=$1 AND t.account_id=h.account_id
 WHERE NOT t.deleted AND t.status<>'REJECTED' AND (t.payee_id=(b.metadata->>'startingBalPayeeId')::uuid) IS NOT TRUE
  AND NOT EXISTS (SELECT FROM held o WHERE o.goal_id=h.goal_id AND o.account_id=t.transfer_account_id) GROUP BY 1
)
SELECT coalesce(jsonb_agg(jsonb_build_object('id',g.id,'name',g.name,'description',g.description,'kind',g.kind,'deadline',g.deadline,'amount',g.amount,'months',g.months,
  'scope',g.scope,'loanId',g.loan_id,'startMonth',g.start_month,
  'cameFrom',(SELECT t.category_id FROM transactions t JOIN held h ON h.goal_id=g.id AND h.account_id=t.transfer_account_id
   JOIN categories c ON c.id=t.category_id AND NOT c.deleted AND NOT c.is_system JOIN budgets b ON b.id=$1
   WHERE t.budget_id=$1 AND t.amount<0 AND NOT t.deleted AND t.status<>'REJECTED' AND c.id IS DISTINCT FROM (b.metadata->>'inflowCategoryId')::uuid
    AND NOT EXISTS (SELECT FROM plan_goal_categories o WHERE o.category_id=c.id AND o.role='fund') ORDER BY t.date DESC,t.id LIMIT 1),
  'accounts',(SELECT coalesce(jsonb_agg(jsonb_build_object('accountId',h.account_id,'moved',coalesce(m.moved,0),'pace',round(coalesce(m.pace,0),2)) ORDER BY h.name),'[]')
   FROM held h LEFT JOIN moves m ON m.account_id=h.account_id WHERE h.goal_id=g.id),
  'expenses',(SELECT coalesce(jsonb_agg(c.category_id),'[]') FROM plan_goal_categories c JOIN categories x ON x.id=c.category_id AND NOT x.deleted WHERE c.goal_id=g.id AND c.role='expense'),
  'funds',(SELECT coalesce(jsonb_agg(jsonb_build_object('categoryId',c.category_id,'target',c.target,
    'spent',(SELECT coalesce(-sum(t.amount),0) FROM budget_transactions t WHERE t.budget_id=$1 AND t.category_id=c.category_id AND left(t.date,7)>=g.start_month AND t.date<=u.until)
     -- Moving money into the goal's own account isn't spending it.
     +(SELECT coalesce(sum(t.amount),0) FROM transactions t JOIN held h ON h.goal_id=g.id AND h.account_id=t.transfer_account_id
       JOIN accounts a ON a.id=t.account_id AND NOT a.deleted AND a.type IN `+budgetAccountTypes+` AND (a.budget_start_date IS NULL OR t.date>=a.budget_start_date::text)
       WHERE t.budget_id=$1 AND t.category_id=c.category_id AND NOT t.deleted AND t.status<>'REJECTED' AND left(t.date,7)>=g.start_month AND t.date<=u.until),
    'moving',(SELECT coalesce(-sum(t.amount),0) FROM transactions t JOIN held h ON h.goal_id=g.id AND h.account_id=t.transfer_account_id
       JOIN accounts a ON a.id=t.account_id AND NOT a.deleted AND a.type IN `+budgetAccountTypes+` AND (a.budget_start_date IS NULL OR t.date>=a.budget_start_date::text)
       WHERE t.budget_id=$1 AND t.category_id=c.category_id AND NOT t.deleted AND t.status<>'REJECTED' AND t.date>$2 AND t.date<=u.until)) ORDER BY x.name),'[]')
   FROM plan_goal_categories c JOIN categories x ON x.id=c.category_id AND NOT x.deleted WHERE c.goal_id=g.id AND c.role='fund')) ORDER BY g.deadline NULLS LAST,g.created_at),'[]')
 FROM plan_goals g
 -- What a category has available covers this whole month, so its spending does too.
 -- An account inside the budget holds today's money: spending still to come is in it.
 CROSS JOIN LATERAL (SELECT CASE WHEN EXISTS (SELECT FROM held h WHERE h.goal_id=g.id AND h.type IN ('checking','savings')) THEN $2 ELSE left($2,7)||'-31' END AS until) u
 WHERE g.budget_id=$1`, b, today)
}

func (r *planGoalRepo) SavePlanGoal(ctx context.Context, op model.AuditOperation, g model.PlanGoal, create bool) error {
	action, sql := "UPDATE", `UPDATE plan_goals SET name=$3,deadline=nullif($5,''),months=nullif($6,0),scope=nullif($7,''),loan_id=$8,start_month=$9,amount=nullif($10::numeric,0),description=coalesce($11,description),updated_at=now()
 WHERE id=$1 AND budget_id=$2 AND kind=$4 AND ($8::uuid IS NULL OR EXISTS (SELECT FROM accounts a JOIN loan_metadata m ON m.account_id=a.id AND NOT m.deleted WHERE a.id=$8 AND a.budget_id=$2 AND NOT a.deleted))`
	if create {
		action, sql = "CREATE", `INSERT INTO plan_goals(id,budget_id,name,kind,deadline,months,scope,loan_id,start_month,amount,description)
 SELECT $1,$2,$3,$4,nullif($5,''),nullif($6::smallint,0),nullif($7,''),$8::uuid,$9,nullif($10::numeric,0),coalesce($11::text,'') WHERE $8::uuid IS NULL OR EXISTS (SELECT FROM accounts a JOIN loan_metadata m ON m.account_id=a.id AND NOT m.deleted WHERE a.id=$8 AND a.budget_id=$2 AND NOT a.deleted)`
	}
	err := r.execOne(ctx, notFoundError("goal or loan"), sql,
		g.ID, op.BudgetID, g.Name, g.Kind, g.Deadline, g.Months, g.Scope, g.LoanID, g.StartMonth, g.Amount, g.Description)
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
	if err := r.saveAccounts(ctx, op.BudgetID, g); err != nil {
		return err
	}
	return r.recordChange(ctx, op, "plan_goal", g.ID, 1, action, map[string]any{"name": setTo(g.Name)})
}

// saveAccounts replaces the accounts that hold a goal's money. Nil keeps them.
func (r *planGoalRepo) saveAccounts(ctx context.Context, budget uuid.UUID, g model.PlanGoal) error {
	if g.Accounts == nil {
		return nil
	}
	if err := r.exec(ctx, `DELETE FROM plan_goal_accounts WHERE goal_id=$1`, g.ID); err != nil {
		return err
	}
	ids := []uuid.UUID{}
	for _, a := range g.Accounts {
		ids = append(ids, a.AccountID)
	}
	tag, err := r.Executor(ctx).Exec(ctx, `INSERT INTO plan_goal_accounts(account_id,goal_id)
 SELECT id,$1 FROM accounts WHERE id=ANY($3) AND budget_id=$2 AND NOT deleted AND type IN ('checking','savings','asset')`, g.ID, budget, ids)
	if isUniqueViolation(err) {
		return repository.ErrAuditConflict
	}
	if err != nil {
		return err
	}
	if int(tag.RowsAffected()) != len(ids) {
		return notFoundError("account")
	}
	return nil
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
