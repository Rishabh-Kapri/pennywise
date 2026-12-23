-- +goose Up
-- The least a person wants to keep in an account. Forecasts warn below it.
CREATE TABLE account_minimums (
 account_id uuid PRIMARY KEY REFERENCES accounts(id) ON DELETE CASCADE,
 budget_id uuid NOT NULL REFERENCES budgets(id) ON DELETE CASCADE,
 amount numeric(14,2) NOT NULL CHECK (amount>0)
);
CREATE INDEX account_minimums_budget ON account_minimums(budget_id);

-- +goose Down
DROP TABLE account_minimums;
