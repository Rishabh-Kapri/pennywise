package postgres

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type emiPlanRepo struct{ BaseRepository }

func NewEMIPlanRepository(pool *pgxpool.Pool) repository.EMIPlanRepository {
	return &emiPlanRepo{BaseRepository: NewBaseRepository(pool)}
}

func (r *emiPlanRepo) EMIPlans(ctx context.Context, b uuid.UUID, transaction *uuid.UUID, today string) ([]model.EMIPlan, error) {
	return queryValue[[]model.EMIPlan](ctx, r, `WITH plan AS (
  SELECT e.*,s.account_id,-s.amount::numeric(14,2) AS cost,s.date AS bought,e.months*e.instalment AS total,
   (SELECT t.id FROM transactions t WHERE t.id=e.credit_id AND `+postedCredit+`) AS credit,
   coalesce((SELECT -sum(t.amount)::numeric(14,2) FROM emi_instalments i JOIN transactions t ON t.id=i.transaction_id
    WHERE i.plan_id=e.id AND NOT i.refused AND `+livePayment+`),0) AS posted,
   (SELECT count(*) FROM generate_series(0,e.months-1) k WHERE e.first_date+make_interval(months=>k)<=$3::text::date)*e.instalment AS scheduled
  FROM emi_plans e JOIN transactions s ON s.id=e.purchase_id AND NOT s.deleted AND s.amount<0
  WHERE e.budget_id=$1 AND ($2::uuid IS NULL OR $2 IN (e.purchase_id,e.credit_id) OR EXISTS (SELECT FROM emi_instalments WHERE plan_id=e.id AND transaction_id=$2 AND NOT refused))
 )
 SELECT coalesce(jsonb_agg(jsonb_build_object('id',e.id,'months',e.months,'instalment',e.instalment,'firstDate',e.first_date,'total',e.total,
  'purchase',(SELECT `+splitTransactionJSON+` FROM transactions t WHERE t.id=e.purchase_id),
  'credit',(SELECT `+splitTransactionJSON+` FROM transactions t WHERE t.id=e.credit),
  'status',x.status,'paid',x.paid,'remaining',greatest(e.total-x.paid,0),
  'instalments',(SELECT coalesce(jsonb_agg(`+splitTransactionJSON+` ORDER BY t.date),'[]') FROM emi_instalments i JOIN transactions t ON t.id=i.transaction_id
   WHERE i.plan_id=e.id AND NOT i.refused AND `+livePayment+`),
  'creditCandidates',CASE WHEN e.credit IS NOT NULL THEN '[]' ELSE (SELECT coalesce(jsonb_agg(`+splitTransactionJSON+` ORDER BY t.date),'[]') FROM transactions t
   WHERE t.budget_id=e.budget_id AND t.account_id=e.account_id AND `+postedCredit+` AND abs(t.amount::numeric(14,2)-e.cost)<1
   AND t.date::date BETWEEN e.bought::date AND e.bought::date+90 AND NOT EXISTS (SELECT FROM emi_plans o WHERE o.credit_id=t.id)
   AND NOT EXISTS (SELECT FROM expected_payment_matches m WHERE m.transaction_id=t.id)) END
  ) ORDER BY e.first_date DESC),'[]')
 FROM plan e CROSS JOIN LATERAL (SELECT CASE WHEN e.credit IS NOT NULL THEN 'converted' WHEN e.posted>0 THEN 'credit_missing' ELSE 'upfront' END AS status,
  CASE WHEN e.credit IS NOT NULL OR e.posted>0 THEN e.posted ELSE e.scheduled END AS paid) x`, b, transaction, today)
}

func (r *emiPlanRepo) MatchInstalments(ctx context.Context, b uuid.UUID) error {
	// A month that has its instalment takes no other, and the closest debit wins.
	// Keep links for undo until a visible plan needs the debit. A user's
	// refusal always blocks automatic matching, even on a hidden plan.
	return r.exec(ctx, `WITH hidden AS (
  SELECT e.id FROM emi_plans e JOIN transactions s ON s.id=e.purchase_id
  WHERE e.budget_id=$1 AND (s.deleted OR s.amount>=0)
 ), due AS (
  SELECT e.id,e.purchase_id,e.instalment,s.account_id,(e.first_date+make_interval(months=>k))::date AS on_date
  FROM emi_plans e JOIN transactions s ON s.id=e.purchase_id AND NOT s.deleted AND s.amount<0
  CROSS JOIN LATERAL generate_series(0,e.months-1) k WHERE e.budget_id=$1
 ), free AS (
  SELECT d.* FROM due d WHERE NOT EXISTS (SELECT FROM emi_instalments i JOIN transactions t ON t.id=i.transaction_id
   WHERE i.plan_id=d.id AND NOT i.refused AND `+livePayment+` AND t.date::date BETWEEN d.on_date-14 AND d.on_date+14)
 ), pairs AS (
  SELECT f.id,t.id AS txn,row_number() OVER (PARTITION BY f.id,f.on_date ORDER BY abs(t.date::date-f.on_date),t.id) AS a,
   row_number() OVER (PARTITION BY t.id ORDER BY abs(t.date::date-f.on_date),f.id) AS b
  FROM free f JOIN transactions t ON t.budget_id=$1 AND t.account_id=f.account_id AND `+livePayment+` AND t.transfer_account_id IS NULL
   AND t.id<>f.purchase_id AND abs(-t.amount::numeric(14,2)-f.instalment)<1 AND t.date::date BETWEEN f.on_date-14 AND f.on_date+14
   AND NOT EXISTS (SELECT FROM emi_instalments i WHERE i.transaction_id=t.id
    AND (i.refused OR i.plan_id NOT IN (SELECT id FROM hidden)))
 )
 INSERT INTO emi_instalments(transaction_id,plan_id) SELECT txn,id FROM pairs WHERE a=1 AND b=1
 ON CONFLICT (transaction_id) DO UPDATE SET plan_id=excluded.plan_id
 WHERE NOT emi_instalments.refused AND emi_instalments.plan_id IN (SELECT id FROM hidden)`,
		b,
	)
}

func (r *emiPlanRepo) SaveEMIPlan(ctx context.Context, op model.AuditOperation, in model.EMIPlanInput) error {
	return r.audited(ctx, op, `INSERT INTO emi_plans(budget_id,purchase_id,months,instalment,first_date)
 SELECT $1,t.id,$3,$4::numeric,$5::text::date FROM transactions t JOIN accounts a ON a.id=t.account_id AND a.type='creditCard'
 WHERE t.id=$2 AND t.budget_id=$1 AND `+livePayment+` AND t.transfer_account_id IS NULL
 ON CONFLICT (purchase_id) DO UPDATE SET months=excluded.months,instalment=excluded.instalment,first_date=excluded.first_date,updated_at=now()`,
		map[string]any{"instalment": in.Instalment, "months": in.Months}, in.PurchaseID, in.Months, in.Instalment, in.FirstDate)
}

func (r *emiPlanRepo) DeleteEMIPlan(ctx context.Context, op model.AuditOperation, id uuid.UUID) error {
	return r.audited(ctx, op, `DELETE FROM emi_plans WHERE budget_id=$1 AND id=$2`, map[string]any{"removed": true}, id)
}

func (r *emiPlanRepo) SetCredit(ctx context.Context, op model.AuditOperation, id uuid.UUID, credit *uuid.UUID, useCategory bool) error {
	if credit != nil {
		if err := r.lockCredit(ctx, op.BudgetID, *credit); err != nil {
			return err
		}
	}
	err := r.audited(ctx, op, `UPDATE emi_plans e SET credit_id=$3,updated_at=now() WHERE e.budget_id=$1 AND e.id=$2 AND ($3::uuid IS NULL OR EXISTS (
 SELECT FROM transactions t JOIN transactions s ON s.id=e.purchase_id AND s.account_id=t.account_id AND s.budget_id=t.budget_id
 WHERE t.id=$3 AND `+postedCredit+` AND NOT EXISTS (SELECT FROM expected_payment_matches m WHERE m.transaction_id=t.id)))`,
		map[string]any{"credit_linked": credit != nil}, id, credit)
	if err != nil || credit == nil || !useCategory {
		return err
	}
	return r.exec(ctx, `UPDATE transactions t SET category_id=copied.category_id,category_parts=copied.parts,version=t.version+1,updated_at=now()
 FROM emi_plans e JOIN transactions source ON source.id=e.purchase_id JOIN transactions credit ON credit.id=e.credit_id `+copiedCategory("NULL::uuid")+`
 WHERE e.id=$1 AND t.id=credit.id AND (t.category_id,t.category_parts) IS DISTINCT FROM (copied.category_id,copied.parts)`, id)
}

func (r *emiPlanRepo) SetInstalment(ctx context.Context, op model.AuditOperation, id, transaction uuid.UUID, linked bool) error {
	return r.audited(ctx, op, `INSERT INTO emi_instalments(transaction_id,plan_id,refused) SELECT t.id,e.id,NOT $4::bool
 FROM emi_plans e JOIN transactions s ON s.id=e.purchase_id JOIN transactions t ON t.account_id=s.account_id AND t.id<>s.id AND `+livePayment+`
 WHERE e.budget_id=$1 AND e.id=$2 AND t.id=$3 ON CONFLICT (transaction_id) DO UPDATE SET plan_id=excluded.plan_id,refused=excluded.refused
 WHERE emi_instalments.refused OR emi_instalments.plan_id=excluded.plan_id`,
		map[string]any{"instalment_linked": linked}, id, transaction, linked)
}

func (r *emiPlanRepo) PostedEMIs(ctx context.Context, b, account uuid.UUID) ([]model.PostedEMI, error) {
	return queryValue[[]model.PostedEMI](ctx, r, `SELECT coalesce(jsonb_agg(jsonb_build_object('Purchase',-s.amount,'Instalment',e.instalment)),'[]')
 FROM emi_plans e JOIN transactions s ON s.id=e.purchase_id AND NOT s.deleted JOIN transactions t ON t.id=e.credit_id AND `+postedCredit+`
 WHERE e.budget_id=$1 AND s.account_id=$2`, b, account)
}

// audited runs a plan write whose first argument is the budget and records it
// against the card.
func (r *emiPlanRepo) audited(ctx context.Context, op model.AuditOperation, sql string, to map[string]any, args ...any) error {
	changes := map[string]any{}
	for field, value := range to {
		changes[field] = setTo(value)
	}
	// Read the card first: a removal leaves nothing to read.
	const card = `SELECT s.account_id FROM transactions s WHERE s.budget_id=$1 AND (s.id=$2 OR s.id=(SELECT purchase_id FROM emi_plans WHERE id=$2))`
	account, err := queryValue[uuid.UUID](ctx, r, card, op.BudgetID, args[0])
	if err != nil {
		return err
	}
	err = r.execOne(ctx, notFoundError("EMI"), sql, append([]any{op.BudgetID}, args...)...)
	if isUniqueViolation(err) {
		return repository.ErrAuditConflict
	}
	if err != nil {
		return err
	}
	return r.recordChange(ctx, op, "emi_plan", account, 1, "UPDATE", changes)
}
