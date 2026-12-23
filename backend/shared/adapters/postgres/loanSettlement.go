package postgres

import (
	"context"
	"errors"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// SaveSettlement runs inside the audited transaction. The account closes even
// though its transactions don't sum to zero: they include interest.
func (r *loanMetadataRepo) SaveSettlement(ctx context.Context, op model.AuditOperation, s model.LoanSettlement) error {
	db := r.Executor(ctx)
	b := op.BudgetID
	if _, err := db.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('loans:'||$1::uuid::text,0))`, b); err != nil {
		return err
	}
	var id uuid.UUID
	err := db.QueryRow(ctx, `SELECT a.id FROM accounts a JOIN loan_metadata lm ON lm.account_id=a.id AND NOT lm.deleted
 WHERE a.budget_id=$1 AND a.id=$2 AND NOT a.deleted AND NOT a.closed AND lm.loan_start_date<=$3 AND a.type IN `+loanAccountTypes+`
 AND NOT EXISTS (SELECT FROM loan_postings p WHERE p.budget_id=$1 AND p.account_id=a.id AND p.amount>0 AND p.date>$3)
 AND ($4::uuid IS NULL OR EXISTS (SELECT FROM loan_postings p WHERE p.budget_id=$1 AND p.account_id=a.id AND p.id=$4 AND p.amount>0))
 AND NOT EXISTS (SELECT FROM recurring_transactions q WHERE q.budget_id=$1 AND NOT q.deleted AND NOT q.paused
  AND (q.account_id=a.id OR q.payee_id=a.transfer_payee_id)) FOR UPDATE OF a,lm`, b, s.AccountID, s.SettledOn, s.PaymentID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return repository.ErrAuditConflict
	}
	if err != nil {
		return err
	}
	// The final payment may still be shared, so the link ends the day after.
	var source uuid.UUID
	var members []uuid.UUID
	var revision int64
	var ends string
	err = db.QueryRow(ctx, `SELECT g.source_id,array_agg(g.account_id),(SELECT max(revision) FROM loan_splits WHERE budget_id=$1),
 greatest($3::text::date+1,min(g.effective_on))::text
 FROM loan_groups g WHERE g.budget_id=$1 AND g.ended_on IS NULL
 AND g.source_id IN (SELECT source_id FROM loan_groups WHERE budget_id=$1 AND account_id=$2 AND ended_on IS NULL)
 GROUP BY g.source_id`, b, s.AccountID, s.SettledOn).Scan(&source, &members, &revision, &ends)
	var unlink *int64
	if err == nil {
		split := model.LoanSplit{Kind: "settled", Revision: revision, SourceID: source, EffectiveOn: ends}
		for _, member := range members {
			split.Parts = append(split.Parts, model.LoanPart{AccountID: member})
		}
		if _, err = r.SaveSplit(ctx, op, split); err != nil {
			return err
		}
		err = db.QueryRow(ctx, `SELECT max(revision) FROM loan_splits WHERE budget_id=$1`, b).Scan(&unlink)
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	_, err = db.Exec(ctx, `WITH saved AS (
 INSERT INTO loan_settlements(account_id,budget_id,settled_on,principal,interest,charges,reference,payment_id,calculated,unlink_revision)
 VALUES ($2,$1,$3::text::date,$4,$5,$6,$7,$8,$9,$10) RETURNING *
 ), closed AS (UPDATE accounts SET closed=TRUE,updated_at=now() WHERE id=$2 AND budget_id=$1)
 INSERT INTO audit_history(budget_id,operation_id,entity_type,entity_id,entity_version,action,changes)
 SELECT $1,$11,'loan_settlement',account_id,1,'CREATE',jsonb_build_object(
 'settled_on',jsonb_build_object('type','set','to',settled_on::text),'amount',jsonb_build_object('type','set','to',principal+interest+charges)) FROM saved`,
		b, s.AccountID, s.SettledOn, s.Principal, s.Interest, s.Charges, s.Reference, s.PaymentID, s.Calculated, unlink, op.ID)
	return err
}

// ReopenLoan refuses once a loan that shared the payment is linked again,
// because its old link could no longer come back.
func (r *loanMetadataRepo) ReopenLoan(ctx context.Context, op model.AuditOperation, account uuid.UUID) error {
	db := r.Executor(ctx)
	b := op.BudgetID
	if _, err := db.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('loans:'||$1::uuid::text,0))`, b); err != nil {
		return err
	}
	tag, err := db.Exec(ctx, `WITH gone AS (
 DELETE FROM loan_settlements s WHERE s.budget_id=$1 AND s.account_id=$2 AND NOT EXISTS (
  SELECT FROM loan_splits x JOIN loan_split_parts p USING(revision) WHERE x.budget_id=$1 AND x.payment_id IS NULL
  AND x.kind='link' AND x.revision>s.unlink_revision
  AND p.account_id IN (SELECT account_id FROM loan_split_parts WHERE revision=s.unlink_revision)) RETURNING *
 ), opened AS (UPDATE accounts a SET closed=FALSE,updated_at=now() FROM gone WHERE a.id=gone.account_id)
 INSERT INTO audit_history(budget_id,operation_id,entity_type,entity_id,entity_version,action,changes)
 SELECT $1,$3,'loan_settlement',account_id,1,'DELETE',jsonb_build_object('settled_on',jsonb_build_object('type','set','from',settled_on::text)) FROM gone`,
		b, account, op.ID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return repository.ErrAuditConflict
	}
	return nil
}
