package postgres

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
)

// billSuggestionRepo finds payments that look like a bill nobody has set up.
type billSuggestionRepo struct {
	BaseRepository
}

func (r *billSuggestionRepo) Suggestions(ctx context.Context, b uuid.UUID, today string) ([]model.RecurringSuggestion, error) {
	return queryValue[[]model.RecurringSuggestion](ctx, r, `WITH paid AS (
  SELECT t.payee_id,t.account_id,CASE WHEN t.category_parts IS NULL THEN t.category_id END AS category_id,t.date::date AS on_date,-t.amount::numeric(14,2) AS amount,
   t.date::date-lag(t.date::date) OVER w AS gap,row_number() OVER (PARTITION BY t.payee_id,t.account_id ORDER BY t.date DESC,t.id) AS n
  FROM transactions t WHERE t.budget_id=$1 AND `+livePayment+` AND t.transfer_account_id IS NULL AND t.payee_id IS NOT NULL
   AND t.date::date>$2::text::date-160 WINDOW w AS (PARTITION BY t.payee_id,t.account_id ORDER BY t.date,t.id)
 ), monthly AS (
  SELECT payee_id,account_id,max(on_date) AS last,round(avg(amount),2) AS amount,min(amount)=max(amount) AS fixed,
   (array_agg(category_id ORDER BY on_date DESC))[1] AS category_id
  FROM paid WHERE n<=3 GROUP BY payee_id,account_id
  HAVING count(*)=3 AND bool_and(n=3 OR gap BETWEEN 26 AND 35) AND max(amount)<=min(amount)*2 AND max(on_date)>=$2::text::date-40
 )
 SELECT coalesce(jsonb_agg(jsonb_build_object('payeeId',p.id,'payee',p.name,'accountId',a.id,'account',a.name,'categoryId',m.category_id,
  'amount',-m.amount,'fixed',m.fixed,'lastDate',m.last,'nextDate',(m.last+interval '1 month')::date) ORDER BY m.amount DESC),'[]')
 FROM monthly m JOIN payees p ON p.id=m.payee_id AND NOT p.deleted JOIN accounts a ON a.id=m.account_id AND NOT a.deleted AND NOT a.closed
 WHERE NOT EXISTS (SELECT FROM recurring_transactions r WHERE r.budget_id=$1 AND r.payee_id=p.id AND NOT r.deleted)
 AND NOT EXISTS (SELECT FROM recurring_dismissals d WHERE d.payee_id=p.id)`, b, today)
}

func (r *billSuggestionRepo) DismissSuggestion(ctx context.Context, b, payee uuid.UUID) error {
	return r.execOne(ctx, notFoundError("payee"), `INSERT INTO recurring_dismissals(payee_id,budget_id) SELECT id,budget_id FROM payees WHERE id=$2 AND budget_id=$1
 ON CONFLICT (payee_id) DO UPDATE SET created_at=now()`, b, payee)
}
