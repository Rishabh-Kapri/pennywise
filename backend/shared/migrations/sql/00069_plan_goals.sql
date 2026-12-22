-- +goose Up
-- An outcome such as six months of expenses. The money for it stays in
-- categories, and their targets are suggested from here, never set silently.
CREATE TABLE plan_goals (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 budget_id uuid NOT NULL REFERENCES budgets(id) ON DELETE CASCADE,
 name text NOT NULL,
 kind text NOT NULL CHECK (kind IN ('emergency','loan','spend')),
 deadline text CHECK (deadline ~ '^[0-9]{4}-(0[1-9]|1[0-2])$'),
 -- emergency: how many months of which expenses
 months smallint CHECK (months BETWEEN 1 AND 60),
 scope text CHECK (scope IN ('usual','essentials')),
 -- loan: the one to pay off by the deadline
 loan_id uuid REFERENCES accounts(id) ON DELETE CASCADE,
 -- spend: the month its spending counts from
 start_month text NOT NULL CHECK (start_month ~ '^[0-9]{4}-(0[1-9]|1[0-2])$'),
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now(),
 CHECK (kind<>'emergency' OR (months IS NOT NULL AND scope IS NOT NULL)),
 CHECK (kind<>'loan' OR (loan_id IS NOT NULL AND deadline IS NOT NULL))
);
CREATE INDEX plan_goals_budget ON plan_goals(budget_id);

CREATE TABLE plan_goal_categories (
 goal_id uuid NOT NULL REFERENCES plan_goals(id) ON DELETE CASCADE,
 category_id uuid NOT NULL REFERENCES categories(id) ON DELETE CASCADE,
 -- fund holds the goal's money; expense is one the emergency fund covers
 role text NOT NULL CHECK (role IN ('fund','expense')),
 -- spend: this category's part of the total
 target numeric(14,2) CHECK (target>0),
 PRIMARY KEY (goal_id,category_id,role)
);
-- The same money can't count toward two goals.
CREATE UNIQUE INDEX plan_goal_categories_fund ON plan_goal_categories(category_id) WHERE role='fund';

-- +goose Down
DROP TABLE plan_goal_categories;
DROP TABLE plan_goals;
