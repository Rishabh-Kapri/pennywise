-- +goose Up
-- A what-if someone wants to come back to. Only its assumptions are kept; the
-- comparison is worked out from the live plan each time.
CREATE TABLE plan_scenarios (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 budget_id uuid NOT NULL REFERENCES budgets(id) ON DELETE CASCADE,
 name text NOT NULL,
 items jsonb NOT NULL CHECK (jsonb_typeof(items)='array'),
 updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX plan_scenarios_budget ON plan_scenarios(budget_id);

-- +goose Down
DROP TABLE plan_scenarios;
