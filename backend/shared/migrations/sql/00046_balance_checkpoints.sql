-- +goose Up
CREATE TABLE balance_checkpoints (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    budget_id uuid NOT NULL REFERENCES budgets(id) ON DELETE CASCADE,
    account_id uuid NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    statement_id uuid NOT NULL REFERENCES statement_imports(id) ON DELETE CASCADE,
    section_index integer NOT NULL,
    statement_version bigint NOT NULL,
    cutoff date NOT NULL,
    balance numeric(18,2) NOT NULL,
    verified_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    verified_by uuid,
    UNIQUE (budget_id, statement_id, section_index, statement_version)
);
CREATE INDEX checkpoint_account ON balance_checkpoints(budget_id,account_id,cutoff DESC);

-- Always recheck the underlying ledger. A backdated edit can invalidate any
-- number of later checkpoints, even when an older statement isn't open.
CREATE VIEW valid_balance_checkpoints WITH (security_invoker = true) AS
SELECT c.* FROM balance_checkpoints c
JOIN statement_imports i ON i.id=c.statement_id AND i.budget_id=c.budget_id
JOIN accounts a ON a.id=c.account_id AND a.budget_id=c.budget_id
WHERE NOT i.deleted AND i.status='ready' AND i.version=c.statement_version AND NOT a.deleted
AND c.balance=(SELECT coalesce(sum(t.amount),0) FROM transactions t
 WHERE t.budget_id=c.budget_id AND t.account_id=c.account_id AND NOT t.deleted
 AND t.status<>'REJECTED' AND t.date::date<=c.cutoff);

-- +goose Down
DROP VIEW valid_balance_checkpoints;
DROP TABLE balance_checkpoints;
