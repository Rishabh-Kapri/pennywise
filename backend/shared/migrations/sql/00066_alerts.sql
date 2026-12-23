-- +goose Up
-- Reminders. The service works out which ones hold right now; a row appears
-- when one starts and resolves when it stops, so each is pushed once.
CREATE TABLE alerts (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 budget_id uuid NOT NULL REFERENCES budgets(id) ON DELETE CASCADE,
 -- What it's about, e.g. bill:<id>:late. One row per subject.
 key text NOT NULL,
 kind text NOT NULL,
 title text NOT NULL,
 body text NOT NULL,
 -- Only this member sees it. Null: everyone in the budget.
 user_id uuid REFERENCES auth_users(id) ON DELETE CASCADE,
 created_at timestamptz NOT NULL DEFAULT now(),
 pushed_at timestamptz,
 resolved_at timestamptz,
 UNIQUE (budget_id,key)
);
CREATE TABLE alert_reads (
 alert_id uuid NOT NULL REFERENCES alerts(id) ON DELETE CASCADE,
 user_id uuid NOT NULL REFERENCES auth_users(id) ON DELETE CASCADE,
 read_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY (alert_id,user_id)
);

-- +goose Down
DROP TABLE alert_reads;
DROP TABLE alerts;
