package postgres

import (
	"context"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func NewLoanLinks(pool *pgxpool.Pool) repository.LoanLinksRepository {
	return &loanMetadataRepo{BaseRepository: NewBaseRepository(pool)}
}

func (r *loanMetadataRepo) Links(ctx context.Context, b uuid.UUID) (model.LoanLinks, error) {
	var links model.LoanLinks
	err := r.Executor(ctx).QueryRow(ctx, `
 SELECT coalesce((SELECT max(revision) FROM loan_splits WHERE budget_id=$1),0),
 coalesce((SELECT jsonb_agg(q ORDER BY "effectiveOn" DESC) FROM (
 SELECT revision,source_id AS "sourceId",effective_on AS "effectiveOn",
 jsonb_agg(jsonb_build_object('accountId',account_id,'amount',amount,'rate',rate) ORDER BY account_id<>source_id,account_id) parts
 FROM loan_terms WHERE budget_id=$1 GROUP BY revision,source_id,effective_on) q),'[]'),
 coalesce((SELECT jsonb_agg(q ORDER BY date DESC,id) FROM (
 SELECT id,version,source_id AS "sourceId",date,total,needs_review AS review,manual,
 jsonb_agg(jsonb_build_object('accountId',account_id,'amount',amount) ORDER BY account_id<>source_id,account_id) parts
 FROM linked_loan_payments WHERE budget_id=$1 GROUP BY id,version,source_id,date,total,needs_review,manual) q),'[]')`, b).Scan(&links.Revision, &links.Plans, &links.Payments)
	return links, err
}

// SaveSplit runs inside the audited transaction. Serialize group membership
// changes and reject stale forms, including concurrent links via a different source.
func (r *loanMetadataRepo) SaveSplit(ctx context.Context, op model.AuditOperation, s model.LoanSplit) error {
	db := r.Executor(ctx)
	b := op.BudgetID
	if _, err := db.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('loans:'||$1::uuid::text,0))`, b); err != nil {
		return err
	}
	ids := make([]uuid.UUID, 0, len(s.Parts))
	for _, p := range s.Parts {
		ids = append(ids, p.AccountID)
	}
	var ok bool
	err := db.QueryRow(ctx, `WITH members AS (
 SELECT a.id FROM accounts a JOIN loan_metadata lm ON lm.account_id=a.id
 WHERE a.budget_id=$1 AND a.id=ANY($2::uuid[]) AND NOT a.deleted
 AND (NOT a.closed OR EXISTS (SELECT FROM loan_terms WHERE budget_id=$1 AND account_id=a.id))
 AND NOT lm.deleted AND lm.loan_start_date<=$4 AND a.type IN `+loanAccountTypes+`
 ORDER BY a.id FOR UPDATE OF a,lm
 )
 SELECT (SELECT count(*) FROM members)=cardinality($2)
 AND coalesce((SELECT max(revision) FROM loan_splits WHERE budget_id=$1),0)=$5
 AND NOT EXISTS (SELECT FROM loan_terms WHERE budget_id=$1 AND
 ((account_id=ANY($2) AND source_id<>$3) OR (source_id=$3 AND NOT account_id=ANY($2))))
 AND (NOT EXISTS(SELECT FROM loan_terms WHERE source_id=$3 AND budget_id=$1)
 OR (SELECT count(DISTINCT account_id) FROM loan_terms WHERE source_id=$3 AND budget_id=$1)=cardinality($2))`, b, ids, s.SourceID, s.EffectiveOn, s.Revision).Scan(&ok)
	if err != nil {
		return err
	}
	if !ok {
		return repository.ErrAuditConflict
	}
	if s.PaymentID != nil {
		var cents int64
		for _, p := range s.Parts {
			cents += int64(p.Amount*100 + 0.5)
		}
		err = db.QueryRow(ctx, `SELECT EXISTS (SELECT FROM transactions t WHERE t.budget_id=$1 AND t.id=$2 AND t.version=$3 AND t.account_id=$4
 AND t.date=$5 AND NOT t.deleted AND t.status<>'REJECTED' AND t.amount>0 AND t.amount*100=$6::bigint
 AND EXISTS(SELECT FROM loan_terms WHERE budget_id=$1 AND source_id=$4 AND effective_on<=t.date::date) FOR UPDATE)`,
			b, s.PaymentID, s.PaymentVersion, s.SourceID, s.EffectiveOn, cents).Scan(&ok)
		if err != nil {
			return err
		}
		if !ok {
			return repository.ErrAuditConflict
		}
	}
	var revision int64
	err = db.QueryRow(ctx, `INSERT INTO loan_splits(budget_id,source_id,operation_id,effective_on,payment_id,payment_version)
 VALUES($1,$2,$3,$4::text::date,$5,nullif($6::bigint,0)) RETURNING revision`, b, s.SourceID, op.ID, s.EffectiveOn, s.PaymentID, s.PaymentVersion).Scan(&revision)
	if err != nil {
		return err
	}
	for _, p := range s.Parts {
		_, err = db.Exec(ctx, `WITH part AS (
 INSERT INTO loan_split_parts(revision,account_id,amount,rate) VALUES($1,$2,$3,$4) RETURNING *)
 INSERT INTO audit_history(budget_id,operation_id,entity_type,entity_id,entity_version,action,changes)
 SELECT $5,$6,'loan_split',account_id,revision,'CREATE',
 jsonb_build_object('amount',jsonb_build_object('type','set','to',amount),
 'effective_on',jsonb_build_object('type','set','to',$7::text)) ||
 CASE WHEN $8 THEN '{}'::jsonb ELSE jsonb_build_object('rate',jsonb_build_object('type','set','to',rate)) END FROM part`,
			revision, p.AccountID, p.Amount, p.Rate, b, op.ID, s.EffectiveOn, s.PaymentID != nil)
		if err != nil {
			return err
		}
	}
	return nil
}
