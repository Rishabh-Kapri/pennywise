package postgres

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// loanLinksRepo is how a loan's payments, settlement and balance checks relate.
type loanLinksRepo struct {
	loanSplitRepo
	loanBalanceCheckRepo
	loanPrepaymentRepo
	loanSettlementRepo
}

type loanSplitRepo struct {
	BaseRepository
}

func NewLoanLinks(pool *pgxpool.Pool) repository.LoanLinksRepository {
	base := NewBaseRepository(pool)
	splits := loanSplitRepo{base}
	return &loanLinksRepo{
		splits,
		loanBalanceCheckRepo{base},
		loanPrepaymentRepo{base, splits},
		loanSettlementRepo{base, splits},
	}
}

func (r *loanSplitRepo) Links(ctx context.Context, b uuid.UUID) (model.LoanLinks, error) {
	var links model.LoanLinks
	err := r.Executor(ctx).QueryRow(ctx, `
 SELECT coalesce((SELECT max(revision) FROM loan_splits WHERE budget_id=$1),0),
 coalesce((SELECT jsonb_agg(jsonb_build_object('accountId',account_id,'effectiveOn',effective_on,'amount',amount,'rate',rate,'base',base)
  ORDER BY effective_on DESC) FROM loan_terms WHERE budget_id=$1),'[]'),
 coalesce((SELECT jsonb_agg(q) FROM (
 SELECT g.source_id AS "sourceId",min(g.effective_on) AS "effectiveOn",g.ended_on AS "endedOn",
 jsonb_agg(jsonb_build_object('accountId',g.account_id,'amount',coalesce(l.amount,0),'rate',coalesce(l.rate,0)) ORDER BY g.account_id<>g.source_id,g.account_id) parts
 FROM loan_groups g LEFT JOIN LATERAL (SELECT amount,rate FROM loan_terms t WHERE t.budget_id=$1 AND t.account_id=g.account_id
  AND t.effective_on<=greatest(current_date,g.effective_on) ORDER BY t.effective_on DESC LIMIT 1) l ON true
 WHERE g.budget_id=$1 GROUP BY g.source_id,g.ended_on ORDER BY g.ended_on DESC NULLS FIRST) q),'[]'),
 coalesce((SELECT jsonb_agg(q ORDER BY date DESC,id) FROM (
 SELECT id,version,source_id AS "sourceId",date,total,needs_review AS review,manual,
 jsonb_agg(jsonb_build_object('accountId',account_id,'amount',amount) ORDER BY account_id<>source_id,account_id) parts
 FROM linked_loan_payments WHERE budget_id=$1 GROUP BY id,version,source_id,date,total,needs_review,manual) q),'[]'),
 coalesce((SELECT jsonb_agg(jsonb_build_object('accountId',account_id,'settledOn',settled_on,'principal',principal,'interest',interest,
 'charges',charges,'reference',reference,'paymentId',payment_id,'calculated',calculated) ORDER BY settled_on DESC) FROM loan_settlements WHERE budget_id=$1),'[]')`, b).Scan(&links.Revision, &links.Terms, &links.Plans, &links.Payments, &links.Settlements)
	return links, err
}

// SaveSplit runs inside the audited transaction. Serialize group membership
// changes and reject stale forms, including concurrent links via a different source.
// It returns the new revision, so several can be saved in one transaction.
func (r *loanSplitRepo) SaveSplit(ctx context.Context, op model.AuditOperation, s model.LoanSplit) (int64, error) {
	b := op.BudgetID
	if err := lockLoans(ctx, r, b); err != nil {
		return 0, err
	}
	ids := make([]uuid.UUID, 0, len(s.Parts))
	for _, p := range s.Parts {
		ids = append(ids, p.AccountID)
	}
	ok, err := queryValue[bool](ctx, r, `WITH members AS (
 SELECT a.id FROM accounts a JOIN loan_metadata lm ON lm.account_id=a.id
 WHERE a.budget_id=$1 AND a.id=ANY($2::uuid[]) AND NOT a.deleted
 AND (NOT a.closed OR cardinality($2)=1 OR EXISTS (SELECT FROM loan_groups WHERE budget_id=$1 AND account_id=a.id AND (ended_on IS NULL OR $7)))
 AND NOT lm.deleted AND lm.loan_start_date<=$4 AND a.type IN `+loanAccountTypes+`
 AND ($6<>'removed' OR lm.loan_start_date<$4)
 ORDER BY a.id FOR UPDATE OF a,lm
 )
 SELECT (SELECT count(*) FROM members)=cardinality($2)
 AND coalesce((SELECT max(revision) FROM loan_splits WHERE budget_id=$1),0)=$5
 AND CASE WHEN cardinality($2)=1 THEN true
 -- A payment's split, and the end of a link, must name exactly the loans linked then.
 WHEN $7 OR $6 IN ('unlink','settled') THEN coalesce((SELECT array_agg(account_id ORDER BY account_id) FROM loan_groups
  WHERE budget_id=$1 AND source_id=$3 AND CASE WHEN $7 THEN effective_on<=$4::text::date AND (ended_on IS NULL OR $4::text::date<ended_on) ELSE ended_on IS NULL END)
  =(SELECT array_agg(x ORDER BY x) FROM unnest($2::uuid[]) x),false)
 ELSE NOT EXISTS (SELECT FROM loan_groups WHERE budget_id=$1 AND ended_on IS NULL AND
  ((account_id=ANY($2) AND source_id<>$3) OR (source_id=$3 AND NOT account_id=ANY($2))))
 AND NOT EXISTS (SELECT FROM loan_groups WHERE budget_id=$1 AND account_id=ANY($2) AND ended_on>$4::text::date)
 AND (SELECT count(*) FROM loan_groups WHERE source_id=$3 AND budget_id=$1 AND ended_on IS NULL) IN (0,cardinality($2)) END`,
		b, ids, s.SourceID, s.EffectiveOn, s.Revision, s.Kind, s.PaymentID != nil)
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, repository.ErrAuditConflict
	}
	if s.PaymentID != nil {
		var cents int64
		for _, p := range s.Parts {
			cents += int64(p.Amount*100 + 0.5)
		}
		ok, err = queryValue[bool](ctx, r, `SELECT EXISTS (SELECT FROM transactions t WHERE t.budget_id=$1 AND t.id=$2 AND t.version=$3 AND t.account_id=$4
 AND t.date=$5 AND NOT t.deleted AND t.status<>'REJECTED' AND t.amount>0 AND t.amount*100=$6::bigint FOR UPDATE)`,
			b, s.PaymentID, s.PaymentVersion, s.SourceID, s.EffectiveOn, cents)
		if err != nil {
			return 0, err
		}
		if !ok {
			return 0, repository.ErrAuditConflict
		}
	}
	revision, err := queryValue[int64](ctx, r, `INSERT INTO loan_splits(budget_id,source_id,operation_id,effective_on,payment_id,payment_version,kind)
 VALUES($1,$2,$3,$4::text::date,$5,nullif($6::bigint,0),$7) RETURNING revision`, b, s.SourceID, op.ID, s.EffectiveOn, s.PaymentID, s.PaymentVersion, s.Kind)
	if err != nil {
		return 0, err
	}
	for _, p := range s.Parts {
		err = r.exec(ctx, `WITH part AS (
 INSERT INTO loan_split_parts(revision,account_id,amount,rate) VALUES($1,$2,$3,$4) RETURNING *)
 INSERT INTO audit_history(budget_id,operation_id,entity_type,entity_id,entity_version,action,changes)
 SELECT $5,$6,'loan_split',account_id,revision,'CREATE',
 CASE WHEN $9 IN ('terms','prepayment') THEN jsonb_build_object('amount',jsonb_build_object('type','set','to',amount)) ELSE jsonb_build_object($9::text,jsonb_build_object('type','set','to',true)) END ||
 jsonb_build_object('effective_on',jsonb_build_object('type','set','to',$7::text)) ||
 CASE WHEN $8 OR $9 NOT IN ('terms','prepayment') THEN '{}'::jsonb ELSE jsonb_build_object('rate',jsonb_build_object('type','set','to',rate)) END FROM part`,
			revision, p.AccountID, p.Amount, p.Rate, b, op.ID, s.EffectiveOn, s.PaymentID != nil, s.Kind)
		if err != nil {
			return 0, err
		}
		if s.PaymentID == nil && s.Kind == "terms" {
			// The first day's terms are the loan's own.
			if err = r.exec(ctx, `UPDATE loan_metadata SET monthly_payment=$2,interest_rate=$3,updated_at=now()
 WHERE account_id=$1 AND loan_start_date=$4`, p.AccountID, p.Amount, p.Rate, s.EffectiveOn); err != nil {
				return 0, err
			}
		}
	}
	return revision, nil
}

// lockLoans keeps two changes to the budget's linked loans apart until the
// transaction ends.
func lockLoans(ctx context.Context, r executor, budget uuid.UUID) error {
	return r.exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('loans:'||$1::uuid::text,0))`, budget)
}
