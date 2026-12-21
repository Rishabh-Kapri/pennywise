-- +goose Up
ALTER TABLE accounts ADD COLUMN budget_start_date date,
 ADD COLUMN budget_opening_balance numeric(18,2),
 ADD CONSTRAINT account_opening_pair CHECK (
 (budget_start_date IS NULL AND budget_opening_balance IS NULL) OR
 (budget_start_date IS NOT NULL AND budget_opening_balance IS NOT NULL AND type IN ('checking','savings','creditCard')));
ALTER TABLE transactions ADD COLUMN prior_budget_category_id uuid;
ALTER TABLE balance_checkpoints ADD COLUMN trusted boolean NOT NULL DEFAULT false;

CREATE VIEW account_postings WITH (security_invoker=true) AS
SELECT t.budget_id,t.account_id,t.id,t.updated_at,t.date,t.amount,t.category_id,t.transfer_transaction_id,t.prior_budget_category_id
FROM transactions t JOIN accounts a ON a.id=t.account_id AND a.budget_id=t.budget_id
WHERE NOT a.deleted AND NOT t.deleted AND t.status<>'REJECTED';

-- Rebase incomplete history at the beginning of the first budget day.
CREATE VIEW account_adjustments WITH (security_invoker=true) AS
SELECT a.budget_id,a.id AS account_id,a.budget_start_date::text AS date,
 a.budget_opening_balance-coalesce((SELECT sum(p.amount) FROM account_postings p
 WHERE p.budget_id=a.budget_id AND p.account_id=a.id AND p.date<a.budget_start_date::text),0) AS amount
FROM accounts a WHERE NOT a.deleted AND a.budget_start_date IS NOT NULL;

CREATE VIEW account_ledger WITH (security_invoker=true) AS
SELECT budget_id,account_id,date,amount,id,updated_at FROM account_postings
UNION ALL SELECT budget_id,account_id,date,amount,NULL::uuid,NULL::timestamptz FROM account_adjustments;

-- The opening adjustment sorts before the first entry of the day. Include
-- rejected rows at zero so the register still shows their running balance.
CREATE VIEW account_running_balances WITH (security_invoker=true) AS
SELECT budget_id,account_id,id,sum(amount) OVER (
 PARTITION BY budget_id,account_id ORDER BY date,updated_at NULLS FIRST,id
 ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW) AS balance
FROM (
 SELECT budget_id,account_id,date,amount,id,updated_at FROM account_ledger
 UNION ALL
 SELECT budget_id,account_id,date,0::numeric,id,updated_at FROM transactions
 WHERE NOT deleted AND status='REJECTED'
) entries;

CREATE VIEW budget_transactions WITH (security_invoker=true) AS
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

-- +goose StatementBegin
DO $$ BEGIN
 IF EXISTS(SELECT FROM pg_roles WHERE rolname='pennywise_agent_ro') THEN
  GRANT SELECT(prior_budget_category_id) ON transactions TO pennywise_agent_ro;
  GRANT SELECT ON account_postings,budget_transactions TO pennywise_agent_ro;
 END IF;
END $$;
-- +goose StatementEnd

-- A restored or replaced transfer must not inherit an old category.
-- +goose StatementBegin
CREATE FUNCTION clear_transfer_category() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 NEW.prior_budget_category_id := NULL;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER clear_transfer_category BEFORE UPDATE OF transfer_transaction_id ON transactions
 FOR EACH ROW WHEN (OLD.transfer_transaction_id IS NOT NULL AND OLD.transfer_transaction_id IS DISTINCT FROM NEW.transfer_transaction_id)
 EXECUTE FUNCTION clear_transfer_category();

-- Serialize backdated writes with checkpoint verification. Keep the original
-- verification record even when its cached balance can no longer be used.
-- +goose StatementBegin
CREATE FUNCTION invalidate_account_anchor() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE k uuid;
BEGIN
 IF TG_OP='UPDATE' AND (OLD.account_id,OLD.date,OLD.amount,OLD.deleted,OLD.status)
 IS NOT DISTINCT FROM (NEW.account_id,NEW.date,NEW.amount,NEW.deleted,NEW.status) THEN RETURN NULL; END IF;
 FOR k IN SELECT DISTINCT x FROM unnest(ARRAY[OLD.account_id,NEW.account_id]) x WHERE x IS NOT NULL ORDER BY x LOOP
  PERFORM pg_advisory_xact_lock(hashtextextended('anchor:'||k::text,0));
  UPDATE balance_checkpoints SET trusted=false WHERE trusted AND account_id=k
   AND ((k=OLD.account_id AND cutoff::text>=OLD.date) OR (k=NEW.account_id AND cutoff::text>=NEW.date));
 END LOOP;
 RETURN NULL;
END $$;
-- +goose StatementEnd
CREATE TRIGGER invalidate_account_anchor AFTER INSERT OR DELETE OR UPDATE OF account_id,date,amount,deleted,status
 ON transactions FOR EACH ROW EXECUTE FUNCTION invalidate_account_anchor();

-- +goose StatementBegin
CREATE FUNCTION account_balance_at(b uuid, acc uuid, through_day date) RETURNS numeric
LANGUAGE sql STABLE AS $$
 SELECT coalesce(c.balance,CASE WHEN a.budget_start_date<=through_day THEN a.budget_opening_balance END,0)
 + coalesce((SELECT sum(p.amount) FROM account_postings p WHERE p.budget_id=b AND p.account_id=acc
 AND p.date<=through_day::text AND p.date>=coalesce((c.cutoff+1)::text,
 CASE WHEN a.budget_start_date<=through_day THEN a.budget_start_date::text END,'')),0)
 FROM accounts a LEFT JOIN LATERAL (
 SELECT cp.cutoff,cp.balance FROM balance_checkpoints cp
 JOIN statement_imports i ON i.id=cp.statement_id AND i.budget_id=cp.budget_id
 WHERE cp.budget_id=b AND cp.account_id=acc AND cp.trusted AND cp.cutoff<=through_day
 AND (a.budget_start_date IS NULL OR through_day<a.budget_start_date OR cp.cutoff>=a.budget_start_date)
 AND NOT i.deleted AND i.status='ready' AND i.version=cp.statement_version
 ORDER BY cp.cutoff DESC LIMIT 1
 ) c ON true WHERE a.budget_id=b AND a.id=acc AND NOT a.deleted
$$;
-- +goose StatementEnd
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
CREATE OR REPLACE VIEW valid_balance_checkpoints WITH (security_invoker = true) AS
SELECT c.id,c.budget_id,c.account_id,c.statement_id,c.section_index,c.statement_version,c.cutoff,c.balance,c.verified_at,c.verified_by FROM balance_checkpoints c
JOIN statement_imports i ON i.id=c.statement_id AND i.budget_id=c.budget_id
JOIN accounts a ON a.id=c.account_id AND a.budget_id=c.budget_id
WHERE NOT i.deleted AND i.status='ready' AND i.version=c.statement_version AND NOT a.deleted
AND c.balance=account_balance_at(c.budget_id,c.account_id,c.cutoff);

-- +goose Down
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
FROM transactions t
JOIN budgets b ON b.id = t.budget_id
JOIN accounts a ON a.id = t.account_id AND a.budget_id = t.budget_id AND a.deleted = FALSE
LEFT JOIN categories c ON c.id = t.category_id AND c.budget_id = t.budget_id AND c.deleted = FALSE
    AND c.id IS DISTINCT FROM (b.metadata ->> 'inflowCategoryId')::uuid
WHERE t.deleted = FALSE
  AND t.status <> 'REJECTED'
  AND a.type IN ('checking', 'savings', 'creditCard');
DROP TRIGGER clear_transfer_category ON transactions;
DROP FUNCTION clear_transfer_category();
DROP TRIGGER invalidate_account_anchor ON transactions;
DROP FUNCTION invalidate_account_anchor();
DROP VIEW valid_balance_checkpoints;
DROP FUNCTION account_balance_at(uuid,uuid,date);
DROP VIEW account_running_balances;
DROP VIEW budget_transactions,account_ledger;
DROP VIEW account_adjustments;
DROP VIEW account_postings;
ALTER TABLE balance_checkpoints DROP COLUMN trusted;
ALTER TABLE transactions DROP COLUMN prior_budget_category_id;
ALTER TABLE accounts DROP COLUMN budget_start_date,DROP COLUMN budget_opening_balance;
CREATE OR REPLACE VIEW valid_balance_checkpoints WITH (security_invoker = true) AS
SELECT c.* FROM balance_checkpoints c
JOIN statement_imports i ON i.id=c.statement_id AND i.budget_id=c.budget_id
JOIN accounts a ON a.id=c.account_id AND a.budget_id=c.budget_id
WHERE NOT i.deleted AND i.status='ready' AND i.version=c.statement_version AND NOT a.deleted
AND c.balance=(SELECT coalesce(sum(t.amount),0) FROM transactions t
 WHERE t.budget_id=c.budget_id AND t.account_id=c.account_id AND NOT t.deleted
 AND t.status<>'REJECTED' AND t.date::date<=c.cutoff);
