-- +goose Up
-- A shop's message that money is coming back, until someone says whether to
-- expect it. It is only what the shop says: it counts nowhere, and becomes an
-- expected_payments row when a person agrees.
CREATE TABLE refund_notices (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 budget_id uuid NOT NULL REFERENCES budgets(id) ON DELETE CASCADE,
 party text NOT NULL CHECK (party<>''),
 amount numeric(14,2) NOT NULL CHECK (amount>0),
 due_date date,
 -- The order, booking or ticket number, when the message gave one.
 reference text NOT NULL DEFAULT '',
 -- The message it came from, so reading that again doesn't ask twice.
 source_key text NOT NULL,
 received_on date NOT NULL,
 -- Answered: expected_id is what it became, or NULL when it was dismissed.
 settled_at timestamptz,
 expected_id uuid REFERENCES expected_payments(id) ON DELETE SET NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE (budget_id,source_key)
);

-- +goose Down
DROP TABLE refund_notices;
