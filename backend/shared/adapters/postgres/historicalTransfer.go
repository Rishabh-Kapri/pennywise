package postgres

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Bind the IDs on confirmation so the same eligibility rules run under lock.
// Only expose a match flag, never original message text or bank references.
const transferPairs = `
WITH entries AS MATERIALIZED (
 SELECT t.id,t.version,t.status,t.account_id,t.date,t.amount,t.payee_id,t.category_id,a.type,a.name account,a.transfer_payee_id,
 coalesce(p.name,'') payee,coalesce(c.name,'') category,
 (SELECT min(s.occurred_at) FROM transaction_sources s WHERE s.budget_id=t.budget_id AND s.transaction_id=t.id) posted,
 ARRAY(SELECT DISTINCT upper(trim(s.ref)) FROM transaction_sources s
  WHERE s.budget_id=t.budget_id AND s.transaction_id=t.id AND length(trim(s.ref))>=6) refs
 FROM transactions t
 JOIN budgets b ON b.id=t.budget_id
 JOIN accounts a ON a.budget_id=b.id AND a.id=t.account_id AND NOT a.deleted
 JOIN payees tp ON tp.budget_id=b.id AND tp.id=a.transfer_payee_id AND tp.transfer_account_id=a.id AND NOT tp.deleted
 LEFT JOIN payees p ON p.budget_id=b.id AND p.id=t.payee_id
 LEFT JOIN categories c ON c.budget_id=b.id AND c.id=t.category_id
 WHERE t.budget_id=$1 AND NOT t.deleted AND t.status<>'REJECTED'
 AND ($2::uuid IS NULL OR t.id IN ($2,$3::uuid))
 AND a.type IN ('checking','savings','creditCard')
 AND t.category_parts IS NULL -- a split payment is a purchase
 AND t.transfer_transaction_id IS NULL AND t.transfer_account_id IS NULL AND p.transfer_account_id IS NULL
 AND (t.payee_id IS NULL OR (NOT p.deleted AND t.payee_id::text IS DISTINCT FROM b.metadata->>'startingBalPayeeId'))
 AND (t.category_id IS NULL OR NOT c.deleted)
 AND NOT EXISTS (SELECT FROM transactions x WHERE x.budget_id=b.id AND NOT x.deleted AND x.transfer_transaction_id=t.id)
), pairs AS (
 SELECT d.id debit,d.version dv,d.account da,d.date dd,d.payee dp,d.category dc,
 c.id credit,c.version cv,c.account ca,c.date cd,c.payee cp,c.category cc,
 c.amount::text amount,d.refs && c.refs matched,
 coalesce(abs(extract(epoch FROM d.posted-c.posted))<=300,false) close_time,
 (lower(trim(d.payee))=lower(trim(c.account)) OR lower(trim(c.payee))=lower(trim(d.account))) account_match,
 'UNAPPROVED' IN (d.status,c.status) AND d.status<>c.status one_pending,
 d.account_id debit_account,c.account_id credit_account,d.transfer_payee_id debit_payee,c.transfer_payee_id credit_payee
 FROM entries d JOIN entries c ON d.amount=-c.amount AND d.account_id<>c.account_id
 WHERE d.amount<0 AND abs(d.date::date-c.date::date)<=3
 AND (cardinality(d.refs)=0 OR cardinality(c.refs)=0 OR d.refs && c.refs)
 -- The same payee on both sides is a purchase and its refund, unless the bank
 -- reference matches. A payee alone isn't enough: it can be the owner's own name.
 AND (d.refs && c.refs OR d.payee_id IS DISTINCT FROM c.payee_id OR d.payee_id IS NULL
  OR (d.type<>'creditCard' AND (d.category_id IS NULL OR d.category_id IS DISTINCT FROM c.category_id)))
 AND NOT EXISTS (SELECT FROM transfer_dismissals v WHERE v.budget_id=$1 AND v.debit_id=d.id AND v.credit_id=c.id
 AND v.debit_version=d.version AND v.credit_version=c.version)
)`

func (r *transferRepo) TransferCandidates(ctx context.Context, b uuid.UUID) ([]model.HistoricalTransfer, error) {
	return queryList(ctx, r, pgx.RowTo[model.HistoricalTransfer], transferPairs+`
 SELECT json_build_object('debit',json_build_object('id',debit,'version',dv,'account',da,'date',dd,'payee',dp,'category',dc),
 'credit',json_build_object('id',credit,'version',cv,'account',ca,'date',cd,'payee',cp,'category',cc),
 'amount',amount,'referenceMatch',matched,'timeMatch',close_time,'accountMatch',account_match,
 'ambiguous',count(*) OVER (PARTITION BY debit)>1 OR count(*) OVER (PARTITION BY credit)>1) FROM pairs
 ORDER BY matched DESC,account_match DESC,close_time DESC,abs(dd::date-cd::date),dd DESC,debit,credit LIMIT 50`, b, nil, nil)
}

func (r *transferRepo) ResolveTransfer(ctx context.Context, b uuid.UUID, p model.HistoricalTransfer, separate bool) error {
	d, c := p.Debit, p.Credit
	if err := r.exec(ctx, `SELECT id FROM transactions WHERE budget_id=$1 AND id IN ($2,$3) ORDER BY id FOR UPDATE`, b, d.ID, c.ID); err != nil {
		return err
	}
	const chosen = `, chosen AS (SELECT * FROM pairs WHERE debit=$2 AND credit=$3 AND dv=$4 AND cv=$5)`
	// Linking to a settled entry confirms a pending half. When both are
	// pending they can still be approved or rejected as a pair.
	query := `UPDATE transactions t SET
 status=CASE WHEN one_pending AND t.status='UNAPPROVED' THEN 'APPROVED' ELSE t.status END,
 transfer_transaction_id=CASE WHEN t.id=debit THEN credit ELSE debit END,
 transfer_account_id=CASE WHEN t.id=debit THEN credit_account ELSE debit_account END,
 payee_id=CASE WHEN t.id=debit THEN credit_payee ELSE debit_payee END,
 prior_budget_category_id=t.category_id,category_id=NULL,version=t.version+1,updated_at=now()
 FROM chosen WHERE t.budget_id=$1 AND t.id IN (debit,credit)`
	expected := int64(2)
	if separate {
		query = `INSERT INTO transfer_dismissals (budget_id,debit_id,credit_id,debit_version,credit_version)
 SELECT $1,debit,credit,dv,cv FROM chosen ON CONFLICT (budget_id,debit_id,credit_id)
 DO UPDATE SET debit_version=excluded.debit_version,credit_version=excluded.credit_version`
		expected = 1
	}
	tag, err := r.Executor(ctx).Exec(ctx, transferPairs+chosen+query, b, d.ID, c.ID, d.Version, c.Version)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != expected {
		return repository.ErrAuditConflict
	}
	return nil
}
