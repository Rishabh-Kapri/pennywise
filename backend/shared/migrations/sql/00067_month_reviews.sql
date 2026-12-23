-- +goose Up
-- A month someone has looked over. What was overspent and not covered simply
-- stays in the category's running balance (category_balances_by_month).
CREATE TABLE month_reviews (
 budget_id uuid NOT NULL REFERENCES budgets(id) ON DELETE CASCADE,
 month text NOT NULL CHECK (month ~ '^[0-9]{4}-(0[1-9]|1[0-2])$'),
 reviewed_at timestamptz NOT NULL DEFAULT now(),
 reviewed_by uuid,
 PRIMARY KEY (budget_id,month)
);

-- +goose Down
DROP TABLE month_reviews;
