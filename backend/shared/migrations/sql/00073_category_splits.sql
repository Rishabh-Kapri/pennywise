-- +goose Up
-- One payment can cover several categories. The parts live on the transaction,
-- so its history, undo and version cover them too:
-- [{"categoryId": uuid, "amount": number}]. NULL means it isn't split.
-- category_id stays the largest part's category, for readers that know one.
ALTER TABLE transactions ADD COLUMN category_parts jsonb;

-- Whether parts split total exactly: two or more, on the same side of zero,
-- each category once, main among them.
-- +goose StatementBegin
CREATE FUNCTION category_parts_match(parts jsonb, total numeric, main uuid) RETURNS boolean
LANGUAGE sql IMMUTABLE AS $$
 SELECT coalesce(count(*)>=2 AND count(amount)=count(*) AND count(DISTINCT category)=count(*)
  AND bool_and(sign(amount)=sign(total) AND amount=round(amount,2)) AND sum(amount)=total AND bool_or(category=main),false)
 FROM (SELECT (p->>'categoryId')::uuid AS category,(p->>'amount')::numeric AS amount FROM jsonb_array_elements(parts) p) x
$$;
-- +goose StatementEnd
-- A writer that changes the amount or category and forgets the parts fails
-- here instead of leaving them wrong.
ALTER TABLE transactions ADD CONSTRAINT category_parts_add_up CHECK (
 category_parts IS NULL OR (transfer_account_id IS NULL AND category_parts_match(category_parts,amount,category_id)));

-- One row per transaction and category: a split payment has one row for each
-- part, any other has one row. Read this, not transactions, for anything added
-- up by category. id repeats, so count DISTINCT id to count payments.
-- A UNION, so a filter on category_id still reaches the index.
CREATE VIEW transaction_lines WITH (security_invoker=true) AS
SELECT t.id,t.budget_id,t.account_id,t.payee_id,t.category_id,t.date,t.amount,t.note,t.status,t.tag_ids,t.deleted,
 t.transfer_account_id,t.transfer_transaction_id,t.prior_budget_category_id,t.person_id,t.attribution_type,false AS split
FROM transactions t WHERE t.category_parts IS NULL
UNION ALL
SELECT t.id,t.budget_id,t.account_id,t.payee_id,(p->>'categoryId')::uuid,t.date,(p->>'amount')::numeric(12,2),t.note,t.status,t.tag_ids,t.deleted,
 t.transfer_account_id,t.transfer_transaction_id,t.prior_budget_category_id,t.person_id,t.attribution_type,true
FROM transactions t CROSS JOIN LATERAL jsonb_array_elements(t.category_parts) p WHERE t.category_parts IS NOT NULL;
CREATE INDEX transactions_split_idx ON transactions (budget_id) WHERE category_parts IS NOT NULL;

-- As in 00055, but by category line. Account balances keep reading whole
-- transactions, so a split can't move them.
CREATE OR REPLACE VIEW budget_transactions WITH (security_invoker=true) AS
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

DROP TRIGGER audit_transactions ON transactions;
CREATE TRIGGER audit_transactions AFTER INSERT OR UPDATE OR DELETE ON transactions
FOR EACH ROW EXECUTE FUNCTION capture_audit_history('amount','category_id','category_parts','account_id','payee_id','date','status','tag_ids','deleted','transfer_account_id','transfer_transaction_id','note','location_lat','location_lng','location_name','location_source','person_id','attribution_type','attribution_source');

-- +goose StatementBegin
DO $$ BEGIN
 IF EXISTS(SELECT FROM pg_roles WHERE rolname='pennywise_agent_ro') THEN
  GRANT SELECT(category_parts) ON transactions TO pennywise_agent_ro;
  GRANT SELECT ON transaction_lines TO pennywise_agent_ro;
 END IF;
END $$;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER audit_transactions ON transactions;
CREATE TRIGGER audit_transactions AFTER INSERT OR UPDATE OR DELETE ON transactions
FOR EACH ROW EXECUTE FUNCTION capture_audit_history('amount','category_id','account_id','payee_id','date','status','tag_ids','deleted','transfer_account_id','transfer_transaction_id','note','location_lat','location_lng','location_name','location_source','person_id','attribution_type','attribution_source');
CREATE OR REPLACE VIEW budget_transactions WITH (security_invoker=true) AS
SELECT p.budget_id,p.account_id,p.date,p.amount,
 CASE WHEN peer.date<other.budget_start_date::text THEN coalesce(p.category_id,p.prior_budget_category_id)
 ELSE p.category_id END AS category_id
FROM account_postings p JOIN accounts a ON a.id=p.account_id AND a.budget_id=p.budget_id
LEFT JOIN transactions peer ON peer.id=p.transfer_transaction_id AND peer.budget_id=p.budget_id
LEFT JOIN accounts other ON other.id=peer.account_id AND other.budget_id=p.budget_id
WHERE a.type IN ('checking','savings','creditCard')
 AND (a.budget_start_date IS NULL OR p.date>=a.budget_start_date::text)
UNION ALL
SELECT budget_id,id,budget_start_date::text,budget_opening_balance,NULL::uuid
FROM accounts WHERE NOT deleted AND budget_start_date IS NOT NULL;
DROP VIEW transaction_lines;
ALTER TABLE transactions DROP COLUMN category_parts;
DROP FUNCTION category_parts_match(jsonb,numeric,uuid);
