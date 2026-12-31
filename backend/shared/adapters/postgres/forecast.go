package postgres

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type forecastRepo struct{ BaseRepository }

func NewForecastRepository(pool *pgxpool.Pool) repository.ForecastRepository {
	return &forecastRepo{BaseRepository: NewBaseRepository(pool)}
}

// The CTEs read one budget's posted entries on its open on-budget accounts.
var forecastBaseSQL = `
WITH open AS (SELECT id,name,type FROM accounts WHERE budget_id=$1 AND NOT deleted AND NOT closed),
posted AS (
 SELECT t.id,t.account_id,t.payee_id,t.category_id,t.date::date AS on_date,t.amount::numeric(14,2) AS amount,t.transfer_account_id
 FROM transactions t JOIN open a ON a.id=t.account_id AND a.type IN ` + budgetAccountTypes + `
 WHERE t.budget_id=$1 AND NOT t.deleted AND t.status<>'REJECTED' AND t.date::date BETWEEN $2::text::date-190 AND $2::text::date
), spending AS (
 -- Spending no bill, rule or instalment plan already accounts for.
 SELECT p.* FROM posted p WHERE p.amount<0 AND p.transfer_account_id IS NULL
 -- A rule covers payments near its amount, as MatchPayments does: prices and bills change.
 AND NOT EXISTS (
   SELECT FROM recurring_transactions r
   WHERE r.budget_id=$1 AND r.account_id=p.account_id AND r.payee_id=p.payee_id AND r.amount<0 AND abs(p.amount-r.amount)<=abs(r.amount)*0.25
   AND NOT r.deleted AND NOT r.paused AND (r.end_date IS NULL OR r.next_date<=r.end_date)
 )
 AND NOT EXISTS (SELECT FROM bills b WHERE b.transaction_id=p.id)
 AND NOT EXISTS (SELECT FROM emi_plans e WHERE e.purchase_id=p.id) AND NOT EXISTS (SELECT FROM emi_instalments e WHERE e.transaction_id=p.id AND NOT e.refused)
), span AS (SELECT greatest(14,least(90,$2::text::date-coalesce(min(on_date),$2::text::date))) AS days FROM posted),
earned AS (
 SELECT p.payee_id,p.account_id,date_trunc('month',p.on_date) AS month,sum(p.amount) AS amount,max(p.on_date) AS on_date
 FROM posted p JOIN budgets b ON b.id=$1 WHERE p.amount>0 AND p.transfer_account_id IS NULL AND p.category_id=(b.metadata->>'inflowCategoryId')::uuid
 AND p.payee_id IS DISTINCT FROM (b.metadata->>'startingBalPayeeId')::uuid
 AND NOT EXISTS (SELECT FROM recurring_transactions r WHERE r.budget_id=$1 AND r.payee_id=p.payee_id AND NOT r.deleted AND r.amount>0)
 AND NOT EXISTS (SELECT FROM expected_payment_matches m WHERE m.transaction_id=p.id)
 GROUP BY 1,2,3
), usual_income AS (
 SELECT payee_id,(array_agg(account_id ORDER BY month DESC))[1] AS account_id,round(avg(amount) FILTER (WHERE n<=3),2) AS amount,max(on_date) AS last
 FROM (SELECT *,row_number() OVER (PARTITION BY payee_id ORDER BY month DESC) AS n FROM earned) e
 WHERE n<=3 AND payee_id IS NOT NULL GROUP BY payee_id
 -- Three months running, still arriving, and about the same each time.
 HAVING count(DISTINCT month)=3 AND max(month)-min(month)<=interval '62 days' AND max(on_date)>=$2::text::date-45 AND max(amount)<=min(amount)*2
), flows AS (
 SELECT category_id,sum(budgeted+activity) FILTER (WHERE month<=left($2,7)) AS available,sum(budgeted) FILTER (WHERE month=left($2,7)) AS budgeted,
  sum(budgeted) FILTER (WHERE month<left($2,7) AND month>=to_char($2::text::date-interval '3 months','YYYY-MM'))/3 AS pace,sum(budgeted+activity) AS total,
  jsonb_object_agg(month,assigned) FILTER (WHERE month>left($2,7) AND assigned<>0) AS assigned FROM (
   SELECT category_id,month,sum(budgeted) AS budgeted,sum(activity) AS activity,sum(budgeted) AS assigned FROM category_flows WHERE budget_id=$1 GROUP BY category_id,month) f GROUP BY category_id
), usual AS (
 SELECT category_id,greatest(-sum(activity),0)/(SELECT greatest(1,least(3,count(DISTINCT month))) FROM category_flows WHERE budget_id=$1
   AND month<left($2,7) AND month>=to_char($2::text::date-interval '3 months','YYYY-MM') AND activity<>0) AS amount
 FROM category_flows WHERE budget_id=$1 AND month<left($2,7) AND month>=to_char($2::text::date-interval '3 months','YYYY-MM') GROUP BY category_id
), invested AS (
 -- Moving money to a deposit or an investment isn't an expense.
 SELECT t.category_id,greatest(-sum(t.amount),0)/(SELECT greatest(1,least(3,count(DISTINCT month))) FROM category_flows WHERE budget_id=$1
   AND month<left($2,7) AND month>=to_char($2::text::date-interval '3 months','YYYY-MM') AND activity<>0) AS amount
 FROM transaction_lines t JOIN accounts a ON a.id=t.account_id AND NOT a.deleted AND a.type IN ` + budgetAccountTypes + ` AND (a.budget_start_date IS NULL OR t.date>=a.budget_start_date::text)
 JOIN accounts o ON o.id=t.transfer_account_id AND o.type='asset'
 WHERE t.budget_id=$1 AND NOT t.deleted AND t.status<>'REJECTED' AND left(t.date,7)<left($2,7) AND left(t.date,7)>=to_char($2::text::date-interval '3 months','YYYY-MM') GROUP BY 1
), loans AS (
 SELECT lm.account_id,a.name,lm.category_id,p.last,g.source_id,
  (SELECT t.transfer_account_id FROM transactions t WHERE t.account_id=coalesce(g.source_id,lm.account_id) AND t.amount>0 AND NOT t.deleted AND t.transfer_account_id IS NOT NULL ORDER BY t.date DESC LIMIT 1) AS payer,
  (SELECT jsonb_agg(jsonb_build_object('from',x.effective_on,'amount',x.amount) ORDER BY x.effective_on) FROM loan_terms x WHERE x.budget_id=$1 AND x.account_id=lm.account_id) AS terms
 FROM loan_metadata lm JOIN open a ON a.id=lm.account_id
 LEFT JOIN LATERAL (SELECT source_id FROM loan_groups g WHERE g.budget_id=$1 AND g.account_id=lm.account_id AND g.effective_on<=$2::text::date AND (g.ended_on IS NULL OR $2::text::date<g.ended_on) LIMIT 1) g ON true
 -- The last payment so far. A payment entered ahead stands in only when there's none.
 CROSS JOIN LATERAL (SELECT coalesce(max(date) FILTER (WHERE date::date BETWEEN $2::text::date-45 AND $2::text::date),min(date) FILTER (WHERE date::date>$2::text::date)) AS last
  FROM loan_postings p WHERE p.budget_id=$1 AND p.account_id=lm.account_id AND p.amount>0) p
 -- A loan nobody has paid lately may be over, so it isn't guessed at.
 WHERE NOT lm.deleted AND p.last::date>=$2::text::date-45 AND NOT EXISTS (SELECT FROM loan_settlements s WHERE s.account_id=lm.account_id)
 AND NOT EXISTS (SELECT FROM recurring_transactions r JOIN payees q ON q.id=r.payee_id WHERE r.budget_id=$1 AND NOT r.deleted AND q.transfer_account_id IN (lm.account_id,g.source_id))
), later AS (
 -- What account_ledger has after today, with a split payment as its parts.
 SELECT t.id,t.account_id,t.payee_id,t.category_id,t.transfer_account_id,t.transfer_transaction_id,left(t.date,10) AS date,t.amount::numeric(14,2) AS amount,
  (SELECT x.amount::numeric(14,2) FROM transactions x WHERE x.id=t.id) AS total,EXISTS (SELECT FROM bills b WHERE b.transaction_id=t.id) AS settles
 FROM transaction_lines t JOIN open a ON a.id=t.account_id AND a.type IN ` + budgetAccountTypes + `
 WHERE t.budget_id=$1 AND NOT t.deleted AND t.status<>'REJECTED' AND t.date>$2
 UNION ALL SELECT NULL,d.account_id,NULL,NULL,NULL,NULL,d.date,d.amount,d.amount,false FROM account_adjustments d JOIN open a ON a.id=d.account_id
 WHERE d.budget_id=$1 AND d.date>$2 AND d.amount<>0
)
SELECT jsonb_build_object(
 'minimums',(SELECT coalesce(jsonb_object_agg(account_id,amount),'{}') FROM account_minimums WHERE budget_id=$1),
 'main',(SELECT a.id FROM open a LEFT JOIN posted p ON p.account_id=a.id AND p.amount<0 WHERE a.type IN ('checking','savings') GROUP BY a.id,a.type ORDER BY count(p.id) DESC,a.type,a.id LIMIT 1),
 'transfers',(SELECT coalesce(jsonb_object_agg(id,transfer_account_id),'{}') FROM payees WHERE budget_id=$1 AND transfer_account_id IS NOT NULL AND NOT deleted),
 'cardPayers',(SELECT coalesce(jsonb_object_agg(account_id,payer),'{}') FROM (SELECT DISTINCT ON (p.account_id) p.account_id,p.transfer_account_id AS payer FROM posted p
   JOIN open c ON c.id=p.account_id AND c.type='creditCard' JOIN open a ON a.id=p.transfer_account_id AND a.type IN ('checking','savings') WHERE p.amount>0 ORDER BY p.account_id,p.on_date DESC) x),
 'closings',(SELECT coalesce(jsonb_object_agg(account_id,closed_on),'{}') FROM card_dues WHERE budget_id=$1),
 'everyday',(SELECT coalesce(jsonb_object_agg(account_id,amount),'{}') FROM (SELECT account_id,round(-sum(amount)/(SELECT days FROM span),2) AS amount FROM spending,span WHERE on_date>$2::text::date-span.days GROUP BY account_id) x),
 'income',(SELECT coalesce(jsonb_agg(jsonb_build_object('payeeId',p.id,'name',p.name,'accountId',u.account_id,'amount',u.amount,'lastDate',u.last) ORDER BY u.amount DESC),'[]') FROM usual_income u JOIN payees p ON p.id=u.payee_id),
 'loans',(SELECT coalesce(jsonb_agg(jsonb_build_object('accountId',account_id,'name',name,'payerId',payer,'sourceId',source_id,'categoryId',category_id,'lastDate',left(last,10),'terms',terms) ORDER BY name),'[]') FROM loans WHERE terms IS NOT NULL),
 'later',(SELECT coalesce(jsonb_agg(jsonb_build_object('id',coalesce(l.id,'00000000-0000-0000-0000-000000000000'),'accountId',l.account_id,'payeeId',l.payee_id,'categoryId',l.category_id,
   'transferAccountId',l.transfer_account_id,'transferId',l.transfer_transaction_id,'date',l.date,'name',CASE WHEN l.id IS NULL THEN 'Opening balance' ELSE coalesce(p.name,'Transaction') END,
   'amount',l.amount,'total',l.total,'settles',l.settles) ORDER BY l.date,l.id,l.amount),'[]') FROM later l LEFT JOIN payees p ON p.id=l.payee_id),
 'readyToAssign',(SELECT coalesce(sum(f.total),0) FROM flows f JOIN budgets b ON b.id=$1 WHERE f.category_id=(b.metadata->>'inflowCategoryId')::uuid),
 'owedAccounts',(SELECT coalesce(jsonb_object_agg(e.id,t.account_id),'{}') FROM expected_payments e JOIN transactions t ON t.id=e.transaction_id JOIN open a ON a.id=t.account_id AND a.type IN ` + budgetAccountTypes + ` WHERE e.budget_id=$1),
 'categories',(SELECT coalesce(jsonb_agg(jsonb_build_object('id',c.id,'name',c.name,'group',coalesce(g.name,''),'budgeted',coalesce(f.budgeted,0),'pace',round(coalesce(f.pace,0),2),'goal',` + categoryGoalJSON("c.id") + `,'available',coalesce(f.available,0),'received',coalesce(rc.amount,0),'usual',round(coalesce(u.amount,0),2),'invested',round(coalesce(iv.amount,0),2),'assigned',coalesce(f.assigned,'{}')) ORDER BY c.name),'[]')
   FROM categories c LEFT JOIN category_groups g ON g.id=c.category_group_id LEFT JOIN flows f ON f.category_id=c.id LEFT JOIN (` + categoryReceipts + `) rc ON rc.category_id=c.id AND rc.month=left($2,7) LEFT JOIN usual u ON u.category_id=c.id LEFT JOIN invested iv ON iv.category_id=c.id JOIN budgets b ON b.id=$1
   WHERE c.budget_id=$1 AND NOT c.deleted AND NOT c.is_system AND c.category_group_id IS DISTINCT FROM (b.metadata->>'ccGroupId')::uuid)
)`

func (r *forecastRepo) ForecastBase(ctx context.Context, b uuid.UUID, today string) (model.ForecastBase, error) {
	return queryValue[model.ForecastBase](ctx, r, forecastBaseSQL, b, today)
}

func (r *forecastRepo) SetMinimum(ctx context.Context, b, account uuid.UUID, amount float64) error {
	if amount == 0 {
		return r.exec(ctx, `DELETE FROM account_minimums WHERE budget_id=$1 AND account_id=$2`, b, account)
	}
	return r.execOne(ctx, notFoundError("account"), `INSERT INTO account_minimums(account_id,budget_id,amount) SELECT id,budget_id,$3::numeric FROM accounts
 WHERE id=$2 AND budget_id=$1 AND NOT deleted AND type IN ('checking','savings') ON CONFLICT (account_id) DO UPDATE SET amount=excluded.amount`,
		b, account, amount,
	)
}

func (r *forecastRepo) HealthMonths(ctx context.Context, b uuid.UUID, fund, accounts []uuid.UUID, from, to string) ([]model.HealthMonth, error) {
	return queryValue[[]model.HealthMonth](ctx, r, `WITH months AS (SELECT to_char(m,'YYYY-MM') AS month FROM generate_series(($3||'-01')::date,($4||'-01')::date,interval '1 month') m),
 fixed AS MATERIALIZED (
  SELECT left(t.date,7) AS month,-sum(t.amount) AS amount FROM transactions t JOIN accounts a ON a.id=t.account_id AND NOT a.deleted AND a.type IN `+budgetAccountTypes+`
  WHERE t.budget_id=$1 AND NOT t.deleted AND t.status<>'REJECTED' AND t.amount<0 AND t.transfer_account_id IS NULL AND left(t.date,7) BETWEEN $3 AND $4
  AND (EXISTS (SELECT FROM recurring_transactions r WHERE r.budget_id=$1 AND r.payee_id=t.payee_id AND NOT r.deleted AND NOT r.paused AND r.amount<0)
   OR EXISTS (SELECT FROM emi_instalments e WHERE e.transaction_id=t.id AND NOT e.refused)) GROUP BY 1
 ), balances AS MATERIALIZED (
  SELECT left(l.date,7) AS month,sum(l.amount) FILTER (WHERE a.type IN ('checking','savings')) AS cash,sum(l.amount) FILTER (WHERE a.type='creditCard') AS cards
  FROM account_ledger l JOIN accounts a ON a.id=l.account_id AND NOT a.deleted AND a.type IN `+budgetAccountTypes+` WHERE l.budget_id=$1 GROUP BY 1
 ), funds AS MATERIALIZED (SELECT month,sum(budgeted+activity) AS amount FROM category_flows WHERE budget_id=$1 AND category_id=ANY($2) GROUP BY month
  UNION ALL SELECT left(w.date,7),sum(w.amount) FROM (SELECT budget_id,account_id,date,amount FROM account_ledger
   UNION ALL SELECT budget_id,account_id,date,amount FROM asset_revaluations) w WHERE w.budget_id=$1 AND w.account_id=ANY($5) GROUP BY 1)
 SELECT coalesce(jsonb_agg(jsonb_build_object('month',m.month,'fixed',coalesce((SELECT amount FROM fixed f WHERE f.month=m.month),0),
  'cash',coalesce((SELECT sum(cash) FROM balances x WHERE x.month<=m.month),0),'cards',coalesce((SELECT sum(cards) FROM balances x WHERE x.month<=m.month),0),
  'fund',coalesce((SELECT sum(amount) FROM funds x WHERE x.month<=m.month),0)) ORDER BY m.month),'[]') FROM months m`, b, fund, from, to, accounts)
}
