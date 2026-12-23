-- +goose Up
-- A card purchase the bank turned into instalments. The purchase, the credit
-- that cancels it and the instalments stay ordinary transactions; this only
-- says they belong together, so spending is counted once.
CREATE TABLE emi_plans (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 budget_id uuid NOT NULL REFERENCES budgets(id) ON DELETE CASCADE,
 purchase_id uuid NOT NULL UNIQUE REFERENCES transactions(id) ON DELETE CASCADE,
 -- NULL until someone confirms it. Never made up.
 credit_id uuid UNIQUE REFERENCES transactions(id) ON DELETE SET NULL,
 months smallint NOT NULL CHECK (months BETWEEN 1 AND 120),
 instalment numeric(14,2) NOT NULL CHECK (instalment>0),
 first_date date NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX emi_plans_budget ON emi_plans(budget_id);

-- A posted instalment belongs to one plan. Importing a statement again finds
-- the same transaction, so it can't count twice.
CREATE TABLE emi_instalments (
 transaction_id uuid PRIMARY KEY REFERENCES transactions(id) ON DELETE CASCADE,
 plan_id uuid NOT NULL REFERENCES emi_plans(id) ON DELETE CASCADE,
 -- The user said this debit isn't an instalment, so it isn't matched again.
 refused boolean NOT NULL DEFAULT false
);
CREATE INDEX emi_instalments_plan ON emi_instalments(plan_id);

-- +goose Down
DROP TABLE emi_instalments;
DROP TABLE emi_plans;
