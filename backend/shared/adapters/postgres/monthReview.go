package postgres

import (
	"context"
	"encoding/json"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type monthReviewRepo struct{ BaseRepository }

func NewMonthReviewRepository(pool *pgxpool.Pool) repository.MonthReviewRepository {
	return &monthReviewRepo{BaseRepository: NewBaseRepository(pool)}
}

func (r *monthReviewRepo) MonthReview(ctx context.Context, b uuid.UUID, month string) (model.MonthReview, error) {
	out := model.MonthReview{Month: month}
	var lines []byte
	err := r.Executor(ctx).QueryRow(ctx, `
 WITH plan AS (SELECT assignments FROM monthly_plans WHERE budget_id=$1 AND month=$2 ORDER BY revision DESC LIMIT 1),
 flows AS (
  SELECT category_id,coalesce(sum(budgeted+activity) FILTER (WHERE month<$2),0) AS opening,coalesce(sum(budgeted) FILTER (WHERE month=$2),0) AS assigned,
   coalesce(-sum(activity) FILTER (WHERE month=$2),0) AS spent,coalesce(sum(budgeted+activity) FILTER (WHERE month<=$2),0) AS closing,sum(budgeted+activity) AS now
  FROM category_flows WHERE budget_id=$1 GROUP BY category_id
 ), due AS (
  SELECT r.category_id,sum(coalesce(b.billed,b.estimate)) AS amount FROM bills b JOIN recurring_transactions r ON r.id=b.rule_id
  WHERE b.budget_id=$1 AND r.category_id IS NOT NULL AND `+openBill+` GROUP BY r.category_id
 ), moves AS (
  SELECT dst.category_id,jsonb_object_agg(src.category_id,src.n) AS sources FROM (SELECT DISTINCT category_id FROM audit_history WHERE budget_id=$1 AND entity_type='monthly_budgets') dst
  CROSS JOIN LATERAL (SELECT s.category_id,count(*) AS n FROM audit_history d JOIN audit_operations o ON o.budget_id=$1 AND o.id=d.operation_id AND o.operation_type='MOVE_MONEY'
   JOIN audit_history s ON s.budget_id=$1 AND s.operation_id=o.id AND s.category_id<>d.category_id
   WHERE d.budget_id=$1 AND d.category_id=dst.category_id AND (d.changes->'budgeted'->>'delta')::numeric>0 GROUP BY s.category_id) src GROUP BY dst.category_id
 )
 SELECT EXISTS (SELECT FROM plan),(SELECT reviewed_at FROM month_reviews WHERE budget_id=$1 AND month=$2),
  coalesce((SELECT f.now FROM flows f JOIN budgets x ON x.id=$1 WHERE f.category_id=(x.metadata->>'inflowCategoryId')::uuid),0)::float8,
  coalesce((SELECT jsonb_agg(jsonb_build_object('id',c.id,'name',c.name,'group',coalesce(g.name,''),'opening',f.opening,'original',coalesce((p.assignments->c.id::text->>'amount')::numeric,0),
   'final',f.assigned,'spent',f.spent,'closing',f.closing,'free',least(f.closing,f.now)-coalesce(d.amount,0),'sources',coalesce(m.sources,'{}'))
   ORDER BY g.name,c.name)
   FROM categories c JOIN flows f ON f.category_id=c.id LEFT JOIN category_groups g ON g.id=c.category_group_id LEFT JOIN plan p ON true
   LEFT JOIN due d ON d.category_id=c.id LEFT JOIN moves m ON m.category_id=c.id
   WHERE c.budget_id=$1 AND NOT c.deleted AND NOT c.is_system
   AND (f.opening<>0 OR f.assigned<>0 OR f.spent<>0 OR coalesce((p.assignments->c.id::text->>'amount')::numeric,0)<>0)),'[]')`, b, month).
		Scan(&out.HasPlan, &out.ReviewedAt, &out.ReadyToAssign, &lines)
	if err != nil {
		return out, err
	}
	// Free and Sources stay inside the server, so they're read apart.
	var hidden []struct {
		Free    float64
		Sources map[uuid.UUID]int
	}
	if err := json.Unmarshal(lines, &out.Lines); err != nil {
		return out, err
	}
	if err := json.Unmarshal(lines, &hidden); err != nil {
		return out, err
	}
	for i := range hidden {
		out.Lines[i].Free, out.Lines[i].Sources = hidden[i].Free, hidden[i].Sources
	}
	return out, nil
}

// MonthDetail lists transactions from budget_transactions, which category_flows
// adds up, so they always sum to the summary's spent.
func (r *monthReviewRepo) MonthDetail(ctx context.Context, b, category uuid.UUID, month string) (model.MonthDetail, error) {
	return queryValue[model.MonthDetail](ctx, r, `SELECT jsonb_build_object(
 'changes',(SELECT coalesce(jsonb_agg(jsonb_build_object('at',o.created_at,'kind',o.operation_type,
   'amount',coalesce((h.changes->'budgeted'->>'delta')::numeric,(h.changes->'budgeted'->>'to')::numeric-coalesce((h.changes->'budgeted'->>'from')::numeric,0)),
   'other',coalesce((SELECT c.name FROM audit_history s JOIN categories c ON c.id=s.category_id WHERE s.budget_id=$1 AND s.operation_id=o.id AND s.category_id<>$2 LIMIT 1),'')) ORDER BY o.created_at),'[]')
  FROM audit_history h JOIN audit_operations o ON o.budget_id=h.budget_id AND o.id=h.operation_id
  WHERE h.budget_id=$1 AND h.entity_type='monthly_budgets' AND h.category_id=$2 AND h.month=$3 AND h.changes ? 'budgeted'),
 'transactions',(SELECT coalesce(jsonb_agg(`+expectedTransactionJSON+` ORDER BY t.date DESC,t.id),'[]') FROM (
   SELECT x.id,x.date,x.amount,x.account_id,x.category_id,p.payee_id FROM budget_transactions x JOIN transactions p ON p.id=x.id AND p.budget_id=x.budget_id
   WHERE x.budget_id=$1 AND x.category_id=$2 AND left(x.date,7)=$3) t))`,
		b, category, month,
	)
}

func (r *monthReviewRepo) MarkReviewed(ctx context.Context, b uuid.UUID, user *uuid.UUID, month string) error {
	return r.exec(ctx, `INSERT INTO month_reviews(budget_id,month,reviewed_by) VALUES($1,$2,$3)
 ON CONFLICT (budget_id,month) DO UPDATE SET reviewed_at=now(),reviewed_by=excluded.reviewed_by`, b, month, user)
}

func (r *monthReviewRepo) Overspent(ctx context.Context, b uuid.UUID, month string) (int, error) {
	return queryValue[int](ctx, r, `SELECT count(*) FROM category_balances_by_month WHERE budget_id=$1 AND month=$2 AND NOT is_system AND available_balance<0
 AND NOT EXISTS (SELECT FROM month_reviews WHERE budget_id=$1 AND month=$2)`, b, month)
}
