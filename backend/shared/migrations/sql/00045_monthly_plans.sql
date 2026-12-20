-- +goose Up
CREATE TABLE monthly_plans (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    budget_id uuid NOT NULL REFERENCES budgets(id) ON DELETE CASCADE,
    month text NOT NULL CHECK (month ~ '^[0-9]{4}-(0[1-9]|1[0-2])$'),
    revision bigint NOT NULL,
    captured_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    captured_by uuid,
    manual boolean NOT NULL,
    assignments jsonb NOT NULL,
    UNIQUE (budget_id,month,revision)
);

-- +goose Down
DROP TABLE monthly_plans;
