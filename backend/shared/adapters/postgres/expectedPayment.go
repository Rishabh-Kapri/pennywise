package postgres

import (
	"context"
	"errors"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type expectedPaymentRepo struct{ BaseRepository }

func NewExpectedPaymentRepository(pool *pgxpool.Pool) repository.ExpectedPaymentRepository {
	return &expectedPaymentRepo{BaseRepository: NewBaseRepository(pool)}
}

// expectedTransactionJSON builds a model.ExpectedTransaction from transactions t.
const expectedTransactionJSON = `jsonb_build_object('id',t.id,'date',t.date,
 'payee',coalesce((SELECT name FROM payees WHERE id=t.payee_id),''),'account',(SELECT name FROM accounts WHERE id=t.account_id),'accountId',t.account_id,
 'amount',t.amount,'categoryId',t.category_id,'categoryName',coalesce((SELECT name FROM categories WHERE id=t.category_id),''))`

// splitTransactionJSON is the same with its split. Not for transaction_lines,
// whose rows are single parts already.
const splitTransactionJSON = `(` + expectedTransactionJSON + `||jsonb_build_object('categoryParts',t.category_parts))`

// postedCredit holds for a transactions row t that brought money in from
// outside the user's own accounts.
const postedCredit = `t.amount>0 AND NOT t.deleted AND t.status<>'REJECTED' AND t.transfer_account_id IS NULL`

// fullAmount holds when credit gives back all of source. Banks round, so up to
// a rupee either way counts.
const fullAmount = `abs(credit.amount::numeric+source.amount::numeric)<1`

// copiedCategory is what credit takes from source, the payment it gives back.
// All of a split payment gives back the same split, its largest part taking any
// rounding. An amount equal to exactly one part gives back that part. Any other
// amount gives a row only for the part someone chose (chosen, an SQL uuid).
func copiedCategory(chosen string) string {
	return `CROSS JOIN LATERAL (
 SELECT source.category_id,NULL::jsonb AS parts WHERE source.category_id IS NOT NULL AND source.category_parts IS NULL
 UNION ALL
 SELECT source.category_id,(SELECT jsonb_agg(jsonb_build_object('categoryId',p->'categoryId','amount',-(p->>'amount')::numeric
   +CASE WHEN p->>'categoryId'=source.category_id::text THEN round(credit.amount::numeric+source.amount::numeric,2) ELSE 0 END)) FROM jsonb_array_elements(source.category_parts) p)
 WHERE source.category_parts IS NOT NULL AND ` + fullAmount + ` AND ` + chosen + ` IS NULL
 UNION ALL
 SELECT min(p->>'categoryId')::uuid,NULL FROM jsonb_array_elements(source.category_parts) p
 WHERE CASE WHEN ` + chosen + ` IS NULL THEN NOT ` + fullAmount + ` AND credit.amount=-(p->>'amount')::numeric ELSE p->>'categoryId'=` + chosen + `::text END HAVING count(*)=1
) copied`
}

// expectedRanking orders the credits t that could settle e, best first. likely
// is an exact amount from the same payee or someone with the same name.
const expectedRanking = `SELECT t.*,round(t.amount::numeric,2)=e.amount-e.received AS exact,
 t.payee_id=source.payee_id OR EXISTS (SELECT FROM payees p WHERE p.id=t.payee_id
  AND (p.name ILIKE '%'||e.pattern||'%' OR length(p.name)>3 AND e.party ILIKE '%'||replace(replace(replace(p.name,'\','\\'),'%','\%'),'_','\_')||'%')) AS known
 FROM transactions t LEFT JOIN transactions source ON source.id=e.transaction_id
 WHERE t.budget_id=e.budget_id AND ` + postedCredit + `
 AND t.date>=coalesce(source.date,(e.created_at-interval '30 days')::date::text)
 AND NOT EXISTS (SELECT FROM expected_payment_matches m WHERE m.transaction_id=t.id)`

const expectedRows = `SELECT p.*,replace(replace(replace(p.party,'\','\\'),'%','\%'),'_','\_') AS pattern,
 coalesce((SELECT sum(t.amount)::numeric(14,2) FROM expected_payment_matches m JOIN transactions t ON t.id=m.transaction_id AND ` + postedCredit + `
  WHERE m.expected_id=p.id),0) AS received
 FROM expected_payments p WHERE p.budget_id=$1`

func (r *expectedPaymentRepo) ExpectedPayments(ctx context.Context, b uuid.UUID, transaction *uuid.UUID, today string) ([]model.ExpectedPayment, error) {
	out := []model.ExpectedPayment{}
	err := r.Executor(ctx).QueryRow(ctx, `WITH e AS (`+expectedRows+`
  AND ($2::uuid IS NULL OR p.transaction_id=$2 OR p.id IN (SELECT expected_id FROM expected_payment_matches WHERE transaction_id=$2)))
 SELECT coalesce(jsonb_agg(jsonb_build_object('id',e.id,'kind',e.kind,'party',e.party,'amount',e.amount,'received',e.received,
  'dueDate',e.due_date,'note',e.note,'status',s.status,
  'transaction',(SELECT `+splitTransactionJSON+` FROM transactions t WHERE t.id=e.transaction_id),
  'matches',(SELECT coalesce(jsonb_agg(`+splitTransactionJSON+` ORDER BY t.date),'[]') FROM expected_payment_matches m JOIN transactions t ON t.id=m.transaction_id
   WHERE m.expected_id=e.id AND `+postedCredit+`),
  'since',(e.created_at AT TIME ZONE 'Asia/Kolkata')::date)||coalesce(best.found,'{}')
  ORDER BY array_position(ARRAY['overdue','waiting','received','closed'],s.status),e.due_date,e.created_at DESC),'[]')
 FROM e CROSS JOIN LATERAL (SELECT CASE WHEN e.received>=e.amount THEN 'received' WHEN e.closed_at IS NOT NULL THEN 'closed'
  WHEN e.due_date<$3::text::date THEN 'overdue' ELSE 'waiting' END AS status) s
 LEFT JOIN LATERAL (SELECT jsonb_build_object('suggestion',`+splitTransactionJSON+`,'why',CASE WHEN t.exact AND t.known THEN 'both' WHEN t.known THEN 'payer' ELSE 'amount' END) AS found
  FROM (`+expectedRanking+`) t WHERE s.status IN ('waiting','overdue') AND t.id<>ALL(e.refused)
  -- Small cashbacks from the same shop aren't a refund that came up short.
  AND (t.exact OR t.known AND t.amount BETWEEN (e.amount-e.received)*0.5 AND (e.amount-e.received)*1.1)
  ORDER BY t.known AND t.exact DESC NULLS LAST,t.known DESC NULLS LAST,t.date DESC,t.id LIMIT 1) best ON true`, b, transaction, today).Scan(&out)
	return out, err
}

func (r *expectedPaymentRepo) ExpectedCandidates(ctx context.Context, b, id uuid.UUID) ([]model.ExpectedTransaction, error) {
	out := []model.ExpectedTransaction{}
	err := r.Executor(ctx).QueryRow(ctx, `WITH e AS (`+expectedRows+` AND p.id=$2)
 SELECT coalesce(jsonb_agg(`+splitTransactionJSON+` ORDER BY t.exact DESC,t.known DESC NULLS LAST,t.date DESC),'[]')
 FROM (SELECT c.* FROM e CROSS JOIN LATERAL (`+expectedRanking+`) c ORDER BY c.exact DESC,c.known DESC NULLS LAST,c.date DESC LIMIT 20) t`, b, id).Scan(&out)
	return out, err
}

func (r *expectedPaymentRepo) SaveExpected(ctx context.Context, op model.AuditOperation, id uuid.UUID, in model.ExpectedPaymentInput, create bool) error {
	db := r.Executor(ctx)
	if create {
		// The purchase must be money that left, and can't be refunded for more
		// than it cost.
		tag, err := db.Exec(ctx, `INSERT INTO expected_payments(id,budget_id,kind,party,amount,due_date,note,transaction_id)
 SELECT $1,$2,$3,$4,$5::numeric,$6::text::date,$7,$8::uuid WHERE $8::uuid IS NULL AND ($3<>'refund' OR $9) OR EXISTS (SELECT FROM transactions t
 WHERE t.id=$8 AND t.budget_id=$2 AND NOT t.deleted AND t.amount<0 AND ($3='lent' OR t.transfer_account_id IS NULL AND $5::numeric<=-t.amount::numeric(14,2)))`,
			id, op.BudgetID, in.Kind, in.Party, in.Amount, in.DueDate, in.Note, in.TransactionID, in.Announced)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return notFoundError("purchase")
		}
		return auditExpected(ctx, db, op, id, "CREATE", "amount", nil, in.Amount)
	}
	var before float64
	err := db.QueryRow(ctx, `SELECT amount FROM expected_payments WHERE id=$1 AND budget_id=$2 FOR UPDATE`, id, op.BudgetID).Scan(&before)
	if err != nil {
		return err
	}
	tag, err := db.Exec(ctx, `UPDATE expected_payments p SET party=$3,amount=$4::numeric,due_date=$5::text::date,note=$6,updated_at=now(),
 closed_at=CASE WHEN $7 THEN coalesce(closed_at,now()) END
 WHERE id=$1 AND budget_id=$2 AND (kind='lent' OR transaction_id IS NULL OR $4::numeric<=(SELECT -amount::numeric(14,2) FROM transactions WHERE id=p.transaction_id))`,
		id, op.BudgetID, in.Party, in.Amount, in.DueDate, in.Note, in.Closed)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return notFoundError("purchase")
	}
	action := "UPDATE"
	if in.Closed {
		action = "CLOSE"
	}
	return auditExpected(ctx, db, op, id, action, "amount", before, in.Amount)
}

func (r *expectedPaymentRepo) DeleteExpected(ctx context.Context, op model.AuditOperation, id uuid.UUID) error {
	db := r.Executor(ctx)
	if err := auditExpected(ctx, db, op, id, "DELETE", "", nil, nil); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `DELETE FROM expected_payments WHERE id=$1 AND budget_id=$2`, id, op.BudgetID)
	return err
}

func (r *expectedPaymentRepo) MatchExpected(ctx context.Context, op model.AuditOperation, id, transaction uuid.UUID, useCategory bool, part *uuid.UUID) error {
	db := r.Executor(ctx)
	var amount float64
	err := db.QueryRow(ctx, `INSERT INTO expected_payment_matches(transaction_id,expected_id)
 SELECT t.id,p.id FROM expected_payments p JOIN transactions t ON t.budget_id=p.budget_id AND t.id=$3 AND t.id IS DISTINCT FROM p.transaction_id AND `+postedCredit+`
 WHERE p.id=$1 AND p.budget_id=$2 FOR SHARE OF t RETURNING (SELECT amount FROM transactions WHERE id=transaction_id)`, id, op.BudgetID, transaction).Scan(&amount)
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		return repository.ErrAuditConflict
	}
	if err != nil {
		return err
	}
	if useCategory && part != nil {
		var split bool
		if err := db.QueryRow(ctx, `SELECT EXISTS (SELECT FROM expected_payments p JOIN transactions source ON source.id=p.transaction_id
 WHERE p.id=$1 AND source.category_parts @> jsonb_build_array(jsonb_build_object('categoryId',$2::uuid)))`, id, part).Scan(&split); err != nil {
			return err
		}
		if !split {
			return notFoundError("category of the purchase")
		}
	}
	if useCategory {
		// Only where a category counts: a tracking account takes none.
		if _, err := db.Exec(ctx, `UPDATE transactions t SET category_id=copied.category_id,category_parts=copied.parts,version=t.version+1,updated_at=now()
 FROM expected_payments p JOIN transactions source ON source.id=p.transaction_id JOIN transactions credit ON credit.id=$2 `+copiedCategory("$3::uuid")+`
 WHERE p.id=$1 AND t.id=credit.id AND (t.category_id,t.category_parts) IS DISTINCT FROM (copied.category_id,copied.parts)
 AND EXISTS (SELECT FROM accounts a WHERE a.id=t.account_id AND a.type IN ('checking','savings','creditCard'))`, id, transaction, part); err != nil {
			return err
		}
	}
	if _, err := db.Exec(ctx, `UPDATE expected_payments SET refused=array_remove(refused,$2) WHERE id=$1`, id, transaction); err != nil {
		return err
	}
	return auditExpected(ctx, db, op, id, "UPDATE", "matched", nil, amount)
}

func (r *expectedPaymentRepo) RefuseExpected(ctx context.Context, op model.AuditOperation, id, transaction uuid.UUID) error {
	db := r.Executor(ctx)
	var amount float64
	err := db.QueryRow(ctx, `UPDATE expected_payments p SET refused=array_append(array_remove(p.refused,t.id),t.id),updated_at=now()
 FROM transactions t WHERE p.id=$1 AND p.budget_id=$2 AND t.id=$3 AND t.budget_id=$2 RETURNING t.amount`, id, op.BudgetID, transaction).Scan(&amount)
	if err != nil {
		return err
	}
	return auditExpected(ctx, db, op, id, "UPDATE", "refused", nil, amount)
}

func (r *expectedPaymentRepo) UnmatchExpected(ctx context.Context, op model.AuditOperation, id, transaction uuid.UUID) error {
	db := r.Executor(ctx)
	var amount float64
	err := db.QueryRow(ctx, `DELETE FROM expected_payment_matches m USING expected_payments p
 WHERE m.transaction_id=$3 AND m.expected_id=$1 AND p.id=$1 AND p.budget_id=$2 RETURNING (SELECT amount FROM transactions WHERE id=m.transaction_id)`,
		id, op.BudgetID, transaction).Scan(&amount)
	if err != nil {
		return err
	}
	// Or the next look would suggest it again.
	if _, err := db.Exec(ctx, `UPDATE expected_payments SET refused=array_append(refused,$2) WHERE id=$1`, id, transaction); err != nil {
		return err
	}
	return auditExpected(ctx, db, op, id, "UPDATE", "matched", amount, nil)
}

// auditExpected records a change to an expected payment that exists. The party
// goes along, since it's what history shows after the row is gone.
func auditExpected(ctx context.Context, db DBTX, op model.AuditOperation, id uuid.UUID, action, field string, from, to any) error {
	changes := map[string]any{}
	if field != "" && from != to {
		changes[field] = map[string]any{"type": "set", "from": from, "to": to}
	}
	if action == "CLOSE" {
		action = "UPDATE"
		changes["closed"] = map[string]any{"type": "set", "to": "Yes"}
	}
	tag, err := db.Exec(ctx, `INSERT INTO audit_history(budget_id,operation_id,entity_type,entity_id,entity_version,action,changes)
 SELECT budget_id,$3,'expected_payment',id,1,$4,$5::jsonb||jsonb_build_object('party',jsonb_build_object('type','set','to',party))
 FROM expected_payments WHERE id=$1 AND budget_id=$2`, id, op.BudgetID, op.ID, action, changes)
	if err == nil && tag.RowsAffected() == 0 {
		return notFoundError("expected payment")
	}
	return err
}
