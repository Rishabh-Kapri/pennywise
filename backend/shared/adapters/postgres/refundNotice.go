package postgres

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
)

// soundsLike holds when two names are likely the same company: close in
// spelling, or one is the other's initials, as banks often write them.
func soundsLike(a, b string) string {
	return `(greatest(word_similarity(lower(` + a + `),lower(` + b + `)),word_similarity(lower(` + b + `),lower(` + a + `)))>0.6
 OR ` + startsInitials(a, b) + ` OR ` + startsInitials(b, a) + `)`
}

// startsInitials holds when a word of name starts with the initials of full,
// three letters or more.
func startsInitials(name, full string) string {
	// Drops the small words, then all but the first letter of each word.
	initials := `regexp_replace(lower(` + full + `),'\m(and|of|the|for|limited|ltd|private|pvt)\M|\Y\w|\W','','g')`
	return `(length(` + initials + `)>=3 AND lower(` + name + `) ~ ('\m'||` + initials + `))`
}

// sameOrder is a refund's reference without what shops write differently from
// one message to the next: case, spaces and punctuation. Empty when it has none.
func sameOrder(reference string) string {
	return `regexp_replace(lower(` + reference + `),'[[:punct:][:space:]]','','g')`
}

// refundPurchases are the payments t notice n could be for: at least as large,
// from the last half year, to someone of that name, and not given back already.
var refundPurchases = `transactions t WHERE t.budget_id=n.budget_id AND NOT t.deleted AND t.status<>'REJECTED' AND t.transfer_account_id IS NULL
 AND -t.amount::numeric(14,2)>=n.amount AND t.date::date BETWEEN n.received_on-180 AND n.received_on
 AND (EXISTS (SELECT FROM payees p WHERE p.id=t.payee_id AND ` + soundsLike("p.name", "n.party") + `)
  OR EXISTS (SELECT FROM transaction_sources s WHERE s.transaction_id=t.id AND s.budget_id=t.budget_id AND ` + soundsLike("s.merchant", "n.party") + `))
 AND n.amount+coalesce((SELECT sum(e.amount) FROM expected_payments e WHERE e.transaction_id=t.id AND e.kind='refund' AND e.closed_at IS NULL),0)<=-t.amount::numeric(14,2)`

func (r *expectedPaymentRepo) RefundNotices(ctx context.Context, b uuid.UUID) ([]model.RefundNotice, error) {
	out := []model.RefundNotice{}
	// The nearest price first: what a shop keeps back is usually small.
	err := r.Executor(ctx).QueryRow(ctx, `SELECT coalesce(jsonb_agg(jsonb_build_object('id',n.id,'party',n.party,'amount',n.amount,'dueDate',n.due_date,
  'reference',n.reference,'receivedOn',n.received_on,
  'purchases',(SELECT coalesce(jsonb_agg(`+splitTransactionJSON+` ORDER BY -t.amount,t.date DESC,t.id),'[]')
   FROM (SELECT t.* FROM `+refundPurchases+` ORDER BY -t.amount,t.date DESC,t.id LIMIT 6) t))
  ORDER BY n.received_on DESC,n.created_at DESC),'[]')
 FROM refund_notices n WHERE n.budget_id=$1 AND n.settled_at IS NULL`, b).Scan(&out)
	return out, err
}

func (r *expectedPaymentRepo) SaveRefundNotice(ctx context.Context, b uuid.UUID, n model.RefundRead) error {
	db := r.Executor(ctx)
	// One at a time, so two messages about a refund can't both ask.
	if _, err := db.Exec(ctx, `SELECT 1 FROM budgets WHERE id=$1 FOR UPDATE`, b); err != nil {
		return err
	}
	// Shops write when a refund starts and again when it is sent, not always with
	// the order number. Two different order numbers are two refunds, whether the
	// earlier one is waiting, accepted or dismissed.
	tag, err := db.Exec(ctx, `UPDATE refund_notices n SET due_date=coalesce(n.due_date,nullif($4,'')::date),
  reference=CASE WHEN `+sameOrder("n.reference")+`='' THEN $5 ELSE n.reference END
 WHERE n.budget_id=$1 AND n.source_key<>$6 AND n.amount=$3::numeric AND abs(n.received_on-$7::text::date)<=60
 AND (`+sameOrder("n.reference")+`='' OR `+sameOrder("$5::text")+`='' OR `+sameOrder("n.reference")+`=`+sameOrder("$5::text")+`) AND `+soundsLike("n.party", "$2::text"),
		b, n.Party, n.Amount, n.DueDate, n.Reference, n.SourceKey, n.ReceivedOn)
	if err != nil || tag.RowsAffected() > 0 {
		return err
	}
	// The user may expect it already. A payment accepted from other notices is for
	// their orders; one added by hand names none, so it could be this refund.
	_, err = db.Exec(ctx, `INSERT INTO refund_notices(budget_id,party,amount,due_date,reference,source_key,received_on)
 SELECT $1,$2,$3::numeric,nullif($4,'')::date,$5,$6,$7::text::date
 WHERE NOT EXISTS (SELECT FROM expected_payments e WHERE e.budget_id=$1 AND e.kind='refund' AND e.amount=$3::numeric
  AND abs((e.created_at AT TIME ZONE 'Asia/Kolkata')::date-$7::text::date)<=60 AND `+soundsLike("e.party", "$2::text")+`
  AND (`+sameOrder("$5::text")+`='' OR (SELECT coalesce(bool_or(`+sameOrder("o.reference")+`=`+sameOrder("$5::text")+`),true)
   FROM refund_notices o WHERE o.expected_id=e.id AND `+sameOrder("o.reference")+`<>'')))
 -- Reading the message again corrects it while nobody has answered.
 ON CONFLICT (budget_id,source_key) DO UPDATE SET party=excluded.party,amount=excluded.amount,due_date=excluded.due_date,reference=excluded.reference
 WHERE refund_notices.settled_at IS NULL`,
		b, n.Party, n.Amount, n.DueDate, n.Reference, n.SourceKey, n.ReceivedOn)
	return err
}

func (r *expectedPaymentRepo) AcceptRefundNotice(ctx context.Context, op model.AuditOperation, id uuid.UUID, purchase *uuid.UUID) (uuid.UUID, error) {
	db := r.Executor(ctx)
	expected, reference := uuid.New(), ""
	in := model.ExpectedPaymentInput{Kind: "refund", TransactionID: purchase, Announced: true}
	if err := db.QueryRow(ctx, `SELECT party,amount,due_date::text,reference FROM refund_notices WHERE id=$1 AND budget_id=$2 AND settled_at IS NULL FOR UPDATE`,
		id, op.BudgetID).Scan(&in.Party, &in.Amount, &in.DueDate, &reference); err != nil {
		return expected, err
	}
	if reference != "" {
		in.Note = "Ref " + reference
	}
	if err := r.SaveExpected(ctx, op, expected, in, true); err != nil {
		return expected, err
	}
	_, err := db.Exec(ctx, `UPDATE refund_notices SET settled_at=now(),expected_id=$2 WHERE id=$1`, id, expected)
	return expected, err
}

func (r *expectedPaymentRepo) DismissRefundNotice(ctx context.Context, b, id uuid.UUID) error {
	tag, err := r.Executor(ctx).Exec(ctx, `UPDATE refund_notices SET settled_at=now() WHERE id=$1 AND budget_id=$2 AND settled_at IS NULL`, id, b)
	if err == nil && tag.RowsAffected() == 0 {
		return notFoundError("refund")
	}
	return err
}
