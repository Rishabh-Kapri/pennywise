package postgres

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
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

// lockCredit makes writes that use a credit take turns, so an EMI and a refund
// can't both take it. Check what uses it in a later statement: this one doesn't
// see what the previous holder wrote. It does nothing outside a transaction.
func (r *BaseRepository) lockCredit(ctx context.Context, budget, credit uuid.UUID) error {
	return r.exec(ctx, `SELECT FROM transactions WHERE id=$1 AND budget_id=$2 FOR NO KEY UPDATE`, credit, budget)
}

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
 AND NOT EXISTS (SELECT FROM expected_payment_matches m WHERE m.transaction_id=t.id)
 AND NOT EXISTS (SELECT FROM emi_plans o JOIN transactions s ON s.id=o.purchase_id AND NOT s.deleted WHERE o.credit_id=t.id)`

const expectedRows = `SELECT p.*,replace(replace(replace(p.party,'\','\\'),'%','\%'),'_','\_') AS pattern,
 coalesce((SELECT sum(t.amount)::numeric(14,2) FROM expected_payment_matches m JOIN transactions t ON t.id=m.transaction_id AND ` + postedCredit + `
  WHERE m.expected_id=p.id),0) AS received
 FROM expected_payments p WHERE p.budget_id=$1`

// refundLimit is the most a single refund can claim on purchase t. Stopping
// an expectation releases its amount, as in the refund notice picker.
func refundLimit(except string) string {
	return `-t.amount::numeric(14,2)-coalesce((SELECT sum(f.amount) FROM expected_payments f
 WHERE f.transaction_id=t.id AND f.kind='refund' AND f.closed_at IS NULL AND f.id IS DISTINCT FROM ` + except + `),0)`
}

func (r *expectedPaymentRepo) ExpectedPayments(ctx context.Context, b uuid.UUID, transaction *uuid.UUID, today string) ([]model.ExpectedPayment, error) {
	return queryValue[[]model.ExpectedPayment](ctx, r, `WITH e AS (`+expectedRows+`
  AND ($2::uuid IS NULL OR p.transaction_id=$2 OR p.id IN (SELECT expected_id FROM expected_payment_matches WHERE transaction_id=$2)))
 SELECT coalesce(jsonb_agg(jsonb_build_object('id',e.id,'kind',e.kind,'party',e.party,'amount',e.amount,'received',e.received,
  'refundLimit',CASE WHEN e.kind='refund' AND e.closed_at IS NULL THEN
   (SELECT greatest(0,`+refundLimit("e.id")+`,least(e.amount,-t.amount::numeric(14,2))) FROM transactions t WHERE t.id=e.transaction_id) END,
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
  ORDER BY t.known AND t.exact DESC NULLS LAST,t.known DESC NULLS LAST,t.date DESC,t.id LIMIT 1) best ON true`, b, transaction, today)
}

func (r *expectedPaymentRepo) ExpectedCandidates(ctx context.Context, b, id uuid.UUID) ([]model.ExpectedTransaction, error) {
	return queryValue[[]model.ExpectedTransaction](ctx, r, `WITH e AS (`+expectedRows+` AND p.id=$2)
 SELECT coalesce(jsonb_agg(`+splitTransactionJSON+` ORDER BY t.exact DESC,t.known DESC NULLS LAST,t.date DESC),'[]')
 FROM (SELECT c.* FROM e CROSS JOIN LATERAL (`+expectedRanking+`) c ORDER BY c.exact DESC,c.known DESC NULLS LAST,c.date DESC LIMIT 20) t`, b, id)
}

func (r *expectedPaymentRepo) SaveExpected(ctx context.Context, op model.AuditOperation, id uuid.UUID, in model.ExpectedPaymentInput, create bool) error {
	return r.InTx(ctx, func(ctx context.Context) error {
		return r.saveExpected(ctx, op, id, in, create)
	})
}

func (r *expectedPaymentRepo) saveExpected(ctx context.Context, op model.AuditOperation, id uuid.UUID, in model.ExpectedPaymentInput, create bool) error {
	var before float64
	var open bool
	if !create {
		// Edits cannot change the kind or purchase. Use the stored values.
		err := r.Executor(ctx).QueryRow(ctx, `SELECT amount,kind,transaction_id,closed_at IS NULL FROM expected_payments
 WHERE id=$1 AND budget_id=$2 FOR UPDATE`, id, op.BudgetID).Scan(&before, &in.Kind, &in.TransactionID, &open)
		if err != nil {
			return err
		}
	}
	// One that is open and doesn't grow claims nothing new. Refunds saved before
	// there was a limit can be over it, and must stay editable.
	claims := create || !in.Closed && (!open || in.Amount > before)
	if in.Kind == "refund" && in.TransactionID != nil && claims {
		// Lock first, then sum in a fresh READ COMMITTED snapshot so a concurrent
		// save that held the purchase lock is included.
		if err := r.execOne(ctx, notFoundError("purchase"), `SELECT 1 FROM transactions
 WHERE id=$1 AND budget_id=$2 FOR NO KEY UPDATE`, in.TransactionID, op.BudgetID); err != nil {
			return err
		}
		if err := r.execOne(ctx, notFoundError("purchase"), `SELECT 1 FROM transactions t
 WHERE t.id=$1 AND t.budget_id=$2 AND $3::numeric<=`+refundLimit("$4::uuid"), in.TransactionID, op.BudgetID, in.Amount, id); err != nil {
			return err
		}
	}
	if create {
		// The purchase must be money that left, and can't be refunded for more
		// than it cost.
		err := r.execOne(ctx, notFoundError("purchase"), `INSERT INTO expected_payments(id,budget_id,kind,party,amount,due_date,note,transaction_id)
 SELECT $1,$2,$3,$4,$5::numeric,$6::text::date,$7,$8::uuid WHERE $8::uuid IS NULL AND ($3<>'refund' OR $9) OR EXISTS (SELECT FROM transactions t
 WHERE t.id=$8 AND t.budget_id=$2 AND NOT t.deleted AND t.amount<0 AND ($3='lent' OR t.transfer_account_id IS NULL AND $5::numeric<=-t.amount::numeric(14,2)))`,
			id, op.BudgetID, in.Kind, in.Party, in.Amount, in.DueDate, in.Note, in.TransactionID, in.Announced)
		if err != nil {
			return err
		}

		return r.audit(ctx, op, id, "CREATE", "amount", nil, in.Amount)
	}
	err := r.execOne(ctx, notFoundError("purchase"), `UPDATE expected_payments p SET party=$3,amount=$4::numeric,due_date=$5::text::date,note=$6,updated_at=now(),
 closed_at=CASE WHEN $7 THEN coalesce(closed_at,now()) END
 WHERE id=$1 AND budget_id=$2 AND (kind='lent' OR transaction_id IS NULL OR $4::numeric<=(SELECT -amount::numeric(14,2) FROM transactions WHERE id=p.transaction_id))`,
		id, op.BudgetID, in.Party, in.Amount, in.DueDate, in.Note, in.Closed)
	if err != nil {
		return err
	}
	action := "UPDATE"
	if in.Closed {
		action = "CLOSE"
	}
	return r.audit(ctx, op, id, action, "amount", before, in.Amount)
}

func (r *expectedPaymentRepo) DeleteExpected(ctx context.Context, op model.AuditOperation, id uuid.UUID) error {
	if err := r.audit(ctx, op, id, "DELETE", "", nil, nil); err != nil {
		return err
	}
	return r.exec(ctx, `DELETE FROM expected_payments WHERE id=$1 AND budget_id=$2`, id, op.BudgetID)
}

func (r *expectedPaymentRepo) MatchExpected(ctx context.Context, op model.AuditOperation, id, transaction uuid.UUID, useCategory bool, part *uuid.UUID) error {
	if err := r.lockCredit(ctx, op.BudgetID, transaction); err != nil {
		return err
	}
	// An EMI whose purchase was deleted is shown nowhere, so it lets go here.
	if err := r.exec(ctx, `UPDATE emi_plans e SET credit_id=NULL,updated_at=now() FROM transactions s
 WHERE e.credit_id=$1 AND e.budget_id=$2 AND s.id=e.purchase_id AND s.deleted`, transaction, op.BudgetID); err != nil {
		return err
	}
	amount, err := queryValue[float64](ctx, r, `INSERT INTO expected_payment_matches(transaction_id,expected_id)
 SELECT t.id,p.id FROM expected_payments p JOIN transactions t ON t.budget_id=p.budget_id AND t.id=$3 AND t.id IS DISTINCT FROM p.transaction_id AND `+postedCredit+`
 WHERE p.id=$1 AND p.budget_id=$2 AND NOT EXISTS (SELECT FROM emi_plans o WHERE o.credit_id=t.id)
 RETURNING (SELECT amount FROM transactions WHERE id=transaction_id)`, id, op.BudgetID, transaction)
	if isUniqueViolation(err) {
		return repository.ErrAuditConflict
	}
	if err != nil {
		return err
	}
	if useCategory && part != nil {
		split, err := queryValue[bool](ctx, r, `SELECT EXISTS (SELECT FROM expected_payments p JOIN transactions source ON source.id=p.transaction_id
 WHERE p.id=$1 AND source.category_parts @> jsonb_build_array(jsonb_build_object('categoryId',$2::uuid)))`, id, part)
		if err != nil {
			return err
		}
		if !split {
			return notFoundError("category of the purchase")
		}
	}
	if useCategory {
		// Only where a category counts: a tracking account takes none.
		if err := r.exec(ctx, `WITH moved AS (UPDATE transactions t SET category_id=copied.category_id,category_parts=copied.parts,version=t.version+1,updated_at=now()
 FROM expected_payments p JOIN transactions source ON source.id=p.transaction_id JOIN transactions credit ON credit.id=$2 `+copiedCategory("$3::uuid")+`
 WHERE p.id=$1 AND t.id=credit.id AND (t.category_id,t.category_parts) IS DISTINCT FROM (copied.category_id,copied.parts)
 AND EXISTS (SELECT FROM accounts a WHERE a.id=t.account_id AND a.type IN ('checking','savings','creditCard')) RETURNING t.id)
 -- before is the credit as it was: a statement doesn't see its own update.
 UPDATE expected_payment_matches m SET previous=jsonb_build_object('categoryId',before.category_id,'parts',before.category_parts,'version',before.version+1)
 FROM moved JOIN transactions before ON before.id=moved.id WHERE m.transaction_id=moved.id`, id, transaction, part); err != nil {
			return err
		}
	}
	if err := r.exec(ctx, `UPDATE expected_payments SET refused=array_remove(refused,$2) WHERE id=$1`, id, transaction); err != nil {
		return err
	}
	return r.audit(ctx, op, id, "UPDATE", "matched", nil, amount)
}

func (r *expectedPaymentRepo) RefuseExpected(ctx context.Context, op model.AuditOperation, id, transaction uuid.UUID) error {
	amount, err := queryValue[float64](ctx, r, `UPDATE expected_payments p SET refused=array_append(array_remove(p.refused,t.id),t.id),updated_at=now()
 FROM transactions t WHERE p.id=$1 AND p.budget_id=$2 AND t.id=$3 AND t.budget_id=$2 RETURNING t.amount`, id, op.BudgetID, transaction)
	if err != nil {
		return err
	}
	return r.audit(ctx, op, id, "UPDATE", "refused", nil, amount)
}

func (r *expectedPaymentRepo) UnmatchExpected(ctx context.Context, op model.AuditOperation, id, transaction uuid.UUID) error {
	amount, err := queryValue[float64](ctx, r, `DELETE FROM expected_payment_matches m USING expected_payments p
 WHERE m.transaction_id=$3 AND m.expected_id=$1 AND p.id=$1 AND p.budget_id=$2 RETURNING (SELECT amount FROM transactions WHERE id=m.transaction_id)`,
		id, op.BudgetID, transaction)
	if err != nil {
		return err
	}
	// Or the next look would suggest it again.
	if err := r.exec(ctx, `UPDATE expected_payments SET refused=array_append(refused,$2) WHERE id=$1`, id, transaction); err != nil {
		return err
	}
	return r.audit(ctx, op, id, "UPDATE", "matched", amount, nil)
}

func (r *expectedPaymentRepo) UndoExpected(ctx context.Context, op model.AuditOperation, id, transaction uuid.UUID) error {
	if err := r.lockCredit(ctx, op.BudgetID, transaction); err != nil {
		return err
	}
	if err := r.exec(ctx, `UPDATE transactions t SET category_id=(m.previous->>'categoryId')::uuid,category_parts=nullif(m.previous->'parts','null'),version=t.version+1,updated_at=now()
 FROM expected_payment_matches m WHERE m.transaction_id=t.id AND m.expected_id=$1 AND t.id=$3 AND t.budget_id=$2 AND t.version=(m.previous->>'version')::bigint`,
		id, op.BudgetID, transaction); err != nil {
		return err
	}
	if err := r.exec(ctx, `DELETE FROM expected_payment_matches m USING expected_payments p
 WHERE m.transaction_id=$3 AND m.expected_id=$1 AND p.id=$1 AND p.budget_id=$2`, id, op.BudgetID, transaction); err != nil {
		return err
	}
	amount, err := queryValue[float64](ctx, r, `UPDATE expected_payments p SET refused=array_remove(p.refused,t.id),updated_at=now()
 FROM transactions t WHERE p.id=$1 AND p.budget_id=$2 AND t.id=$3 AND t.budget_id=$2 RETURNING t.amount`, id, op.BudgetID, transaction)
	if err != nil {
		return err
	}
	return r.audit(ctx, op, id, "UPDATE", "answered", amount, nil)
}

// audit records a change to an expected payment that exists. The party goes
// along, since it's what history shows after the row is gone.
func (r *expectedPaymentRepo) audit(ctx context.Context, op model.AuditOperation, id uuid.UUID, action, field string, from, to any) error {
	changes := map[string]any{}
	if field != "" && from != to {
		changes[field] = map[string]any{"type": "set", "from": from, "to": to}
	}
	if action == "CLOSE" {
		action = "UPDATE"
		changes["closed"] = setTo("Yes")
	}
	return r.execOne(ctx, notFoundError("expected payment"), `INSERT INTO audit_history(budget_id,operation_id,entity_type,entity_id,entity_version,action,changes)
 SELECT budget_id,$3,'expected_payment',id,1,$4,$5::jsonb||jsonb_build_object('party',jsonb_build_object('type','set','to',party))
 FROM expected_payments WHERE id=$1 AND budget_id=$2`, id, op.BudgetID, op.ID, action, changes)
}
