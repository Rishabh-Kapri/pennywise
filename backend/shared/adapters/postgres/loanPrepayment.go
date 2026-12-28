package postgres

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
)

type loanPrepaymentRepo struct {
	BaseRepository
	splits loanSplitRepo
}

// Postings suggests a payment well above the EMI, or a second one in a month
// that already has its EMI.
func (r *loanPrepaymentRepo) Postings(ctx context.Context, b, account uuid.UUID) ([]model.LoanPosting, error) {
	return queryValue[[]model.LoanPosting](ctx, r, `
 WITH posted AS (
 SELECT p.id,p.date,p.amount,t.version,(SELECT l.amount FROM loan_terms l WHERE l.budget_id=$1 AND l.account_id=$2
  AND l.effective_on<=p.date::date ORDER BY l.effective_on DESC LIMIT 1) AS due
 FROM loan_postings p JOIN transactions t ON t.id=p.id WHERE p.budget_id=$1 AND p.account_id=$2 AND p.amount>0
 ), seen AS (
 SELECT p.*,EXISTS (SELECT FROM posted o WHERE o.id<>p.id AND left(o.date,7)=left(p.date,7) AND o.amount>=p.due*0.99
  AND NOT EXISTS (SELECT FROM loan_prepayments x WHERE x.payment_id=o.id AND x.account_id=$2 AND x.amount IS NULL)) AS emi_paid
 FROM posted p
 )
 SELECT coalesce(jsonb_agg(jsonb_build_object('id',p.id,'version',p.version,'date',p.date,'amount',p.amount,
 'prepaid',coalesce(d.amount,0),'effect',coalesce(m.effect,''),'emi',coalesce(l.amount,0),'emiFrom',coalesce(s.effective_on::text,''),
 'suggested',CASE WHEN m.payment_id IS NOT NULL OR p.due IS NULL OR p.due<=0 THEN 0
  WHEN p.emi_paid AND abs(p.amount-p.due)>p.due*0.01 THEN p.amount
  WHEN p.amount>p.due*1.05 THEN p.amount-p.due ELSE 0 END) ORDER BY p.date DESC,p.id),'[]')
 FROM seen p LEFT JOIN loan_prepayments m ON m.payment_id=p.id AND m.account_id=$2
 LEFT JOIN loan_prepaid d ON d.id=p.id AND d.account_id=$2
 LEFT JOIN loan_splits s ON s.revision=m.emi_revision
 LEFT JOIN loan_split_parts l ON l.revision=m.emi_revision AND l.account_id=$2`, b, account)
}

// SavePrepayment runs inside the audited transaction. It replaces the payment's
// earlier mark, and with it any EMI that mark had lowered.
func (r *loanPrepaymentRepo) SavePrepayment(ctx context.Context, op model.AuditOperation, p model.LoanPrepayment) error {
	b := op.BudgetID
	if err := lockLoans(ctx, r, b); err != nil {
		return err
	}
	var source uuid.UUID
	var date string
	err := r.Executor(ctx).QueryRow(ctx, `SELECT account_id,date FROM transactions WHERE budget_id=$1 AND id=$2 AND version=$3
 AND NOT deleted AND status<>'REJECTED' FOR UPDATE`, b, p.PaymentID, p.Version).Scan(&source, &date)
	if err != nil {
		return orNotFound(err, repository.ErrAuditConflict)
	}
	if len(p.Parts) > 0 {
		if _, err = r.splits.SaveSplit(ctx, op, model.LoanSplit{Kind: "terms", Revision: p.Revision, SourceID: source,
			EffectiveOn: date, PaymentID: &p.PaymentID, PaymentVersion: p.Version, Parts: p.Parts}); err != nil {
			return err
		}
	}
	// Dropping the old mark first restores the rate and EMI it was made against.
	if err = r.exec(ctx, `DELETE FROM loan_prepayments WHERE payment_id=$1 AND account_id=$2 AND budget_id=$3`,
		p.PaymentID, p.AccountID, b); err != nil {
		return err
	}
	saved, err := r.execChanged(ctx, `WITH saved AS (
 INSERT INTO loan_prepayments(payment_id,account_id,budget_id,amount,effect)
 SELECT p.id,p.account_id,p.budget_id,nullif($4::numeric,p.amount),$5 FROM loan_postings p JOIN accounts a ON a.id=p.account_id
 WHERE p.budget_id=$1 AND p.id=$2 AND p.account_id=$3 AND p.amount>0 AND coalesce($4::numeric,p.amount)<=p.amount
 AND NOT a.deleted AND NOT a.closed AND a.type IN `+loanAccountTypes+` RETURNING *)
 INSERT INTO audit_history(budget_id,operation_id,entity_type,entity_id,entity_version,action,changes)
 SELECT $1,$6,'loan_prepayment',account_id,1,'CREATE',jsonb_build_object(
 'amount',jsonb_build_object('type','set','to',d.amount),
 'effect',jsonb_build_object('type','set','to',CASE WHEN effect='emi' THEN 'Lower EMI' ELSE 'Shorter term' END),
 'effective_on',jsonb_build_object('type','set','to',d.date))
 FROM saved CROSS JOIN LATERAL (SELECT coalesce(saved.amount,q.amount) AS amount,q.date FROM loan_postings q
  WHERE q.id=saved.payment_id AND q.account_id=saved.account_id) d`, b, p.PaymentID, p.AccountID, p.Amount, p.Effect, op.ID)
	if err != nil {
		return err
	}
	if !saved || (p.Effect == "emi" && p.EMIFrom <= date) {
		return repository.ErrAuditConflict
	}
	if p.Effect != "emi" {
		return nil
	}
	split := model.LoanSplit{Kind: "prepayment", SourceID: p.AccountID, EffectiveOn: p.EMIFrom,
		Parts: []model.LoanPart{{AccountID: p.AccountID, Amount: p.EMI}}}
	err = r.Executor(ctx).QueryRow(ctx, `SELECT coalesce((SELECT max(revision) FROM loan_splits WHERE budget_id=$1),0),
 coalesce((SELECT rate::float8 FROM loan_terms WHERE budget_id=$1 AND account_id=$2 AND effective_on<=$3::text::date ORDER BY effective_on DESC LIMIT 1),0)`,
		b, p.AccountID, p.EMIFrom).Scan(&split.Revision, &split.Parts[0].Rate)
	if err != nil {
		return err
	}
	revision, err := r.splits.SaveSplit(ctx, op, split)
	if err != nil {
		return err
	}
	return r.exec(ctx, `UPDATE loan_prepayments SET emi_revision=$3 WHERE payment_id=$1 AND account_id=$2`,
		p.PaymentID, p.AccountID, revision)
}

func (r *loanPrepaymentRepo) RemovePrepayment(ctx context.Context, op model.AuditOperation, account, payment uuid.UUID) error {
	return r.execOne(ctx, notFoundError("loan prepayment"), `WITH gone AS (
 DELETE FROM loan_prepayments WHERE budget_id=$1 AND account_id=$2 AND payment_id=$3 RETURNING *)
 INSERT INTO audit_history(budget_id,operation_id,entity_type,entity_id,entity_version,action,changes)
 SELECT $1,$4,'loan_prepayment',g.account_id,1,'DELETE',jsonb_build_object(
 'amount',jsonb_build_object('type','set','from',coalesce(g.amount,p.amount)),'effective_on',jsonb_build_object('type','set','from',t.date))
 FROM gone g JOIN transactions t ON t.id=g.payment_id LEFT JOIN loan_postings p ON p.id=g.payment_id AND p.account_id=g.account_id`,
		op.BudgetID, account, payment, op.ID,
	)
}
