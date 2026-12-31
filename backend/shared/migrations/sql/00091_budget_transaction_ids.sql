-- +goose Up
-- As in 00073, with each row's transaction, so a category's total can be listed
-- by the rule that added it up. NULL for an account's opening balance; repeated
-- for a split payment.
CREATE OR REPLACE VIEW budget_transactions WITH (security_invoker=true) AS
SELECT p.budget_id,p.account_id,p.date,p.amount,
 CASE WHEN peer.date<other.budget_start_date::text THEN coalesce(p.category_id,p.prior_budget_category_id)
 ELSE p.category_id END AS category_id,p.id
FROM transaction_lines p JOIN accounts a ON a.id=p.account_id AND a.budget_id=p.budget_id
LEFT JOIN transactions peer ON peer.id=p.transfer_transaction_id AND peer.budget_id=p.budget_id
LEFT JOIN accounts other ON other.id=peer.account_id AND other.budget_id=p.budget_id
WHERE NOT a.deleted AND NOT p.deleted AND p.status<>'REJECTED'
 AND a.type IN ('checking','savings','creditCard')
 AND (a.budget_start_date IS NULL OR p.date>=a.budget_start_date::text)
UNION ALL
SELECT budget_id,id,budget_start_date::text,budget_opening_balance,NULL::uuid,NULL::uuid
FROM accounts WHERE NOT deleted AND budget_start_date IS NOT NULL;

-- +goose Down
-- Replacing a view can't drop a column, so category_flows moves to a new one.
ALTER VIEW budget_transactions RENAME TO budget_transactions_with_ids;
CREATE VIEW budget_transactions WITH (security_invoker=true) AS
SELECT p.budget_id,p.account_id,p.date,p.amount,
 CASE WHEN peer.date<other.budget_start_date::text THEN coalesce(p.category_id,p.prior_budget_category_id)
 ELSE p.category_id END AS category_id
FROM transaction_lines p JOIN accounts a ON a.id=p.account_id AND a.budget_id=p.budget_id
LEFT JOIN transactions peer ON peer.id=p.transfer_transaction_id AND peer.budget_id=p.budget_id
LEFT JOIN accounts other ON other.id=peer.account_id AND other.budget_id=p.budget_id
WHERE NOT a.deleted AND NOT p.deleted AND p.status<>'REJECTED'
 AND a.type IN ('checking','savings','creditCard')
 AND (a.budget_start_date IS NULL OR p.date>=a.budget_start_date::text)
UNION ALL
SELECT budget_id,id,budget_start_date::text,budget_opening_balance,NULL::uuid
FROM accounts WHERE NOT deleted AND budget_start_date IS NOT NULL;
CREATE OR REPLACE VIEW category_flows
WITH (security_invoker = true) AS
SELECT mb.budget_id, mb.category_id, mb.month, mb.budgeted, 0::numeric AS activity
FROM monthly_budgets mb
JOIN budgets b ON b.id = mb.budget_id
JOIN categories c ON c.id = mb.category_id AND c.budget_id = mb.budget_id AND c.deleted = FALSE
WHERE mb.category_id IS DISTINCT FROM (b.metadata ->> 'inflowCategoryId')::uuid
  AND mb.month ~ '^[0-9]{4}-(0[1-9]|1[0-2])$'
UNION ALL
SELECT mb.budget_id, (b.metadata ->> 'inflowCategoryId')::uuid, mb.month, -mb.budgeted, 0::numeric
FROM monthly_budgets mb
JOIN budgets b ON b.id = mb.budget_id
JOIN categories c ON c.id = mb.category_id AND c.budget_id = mb.budget_id AND c.deleted = FALSE
WHERE mb.category_id IS DISTINCT FROM (b.metadata ->> 'inflowCategoryId')::uuid
  AND mb.month ~ '^[0-9]{4}-(0[1-9]|1[0-2])$'
UNION ALL
SELECT t.budget_id,
       COALESCE(c.id, (b.metadata ->> 'inflowCategoryId')::uuid),
       to_char(t.date::date, 'YYYY-MM'),
       0::numeric,
       t.amount
FROM budget_transactions t
JOIN budgets b ON b.id=t.budget_id
LEFT JOIN categories c ON c.id=t.category_id AND c.budget_id=t.budget_id AND NOT c.deleted;
DROP VIEW budget_transactions_with_ids;
-- +goose StatementBegin
DO $$ BEGIN
 IF EXISTS(SELECT FROM pg_roles WHERE rolname='pennywise_agent_ro') THEN
  GRANT SELECT ON budget_transactions TO pennywise_agent_ro;
 END IF;
END $$;
-- +goose StatementEnd
