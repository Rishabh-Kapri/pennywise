-- +goose Up
-- What a tracked asset was worth at the end of a day. Transactions stay the
-- record of money moved in and out; a valuation never touches the budget.
CREATE TABLE asset_valuations (
 account_id uuid NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
 budget_id uuid NOT NULL REFERENCES budgets(id) ON DELETE CASCADE,
 as_of date NOT NULL,
 value numeric(16,2) NOT NULL CHECK (value>=0),
 updated_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY (account_id,as_of)
);
CREATE INDEX asset_valuation_budget ON asset_valuations(budget_id);

-- The change in value each valuation reveals, after money moved since the last
-- one. Summed with the ledger it gives the asset's value on any day.
CREATE VIEW asset_revaluations WITH (security_invoker=true) AS
SELECT budget_id,account_id,as_of::text AS date,gain-lag(gain,1,0::numeric) OVER (PARTITION BY account_id ORDER BY as_of) AS amount
FROM (
 SELECT v.budget_id,v.account_id,v.as_of,v.value-coalesce((SELECT sum(l.amount) FROM account_ledger l
  WHERE l.budget_id=v.budget_id AND l.account_id=v.account_id AND l.date<=v.as_of::text),0) AS gain
 FROM asset_valuations v JOIN accounts a ON a.id=v.account_id AND a.type='asset'
) g;

-- +goose Down
DROP VIEW asset_revaluations;
DROP TABLE asset_valuations;
