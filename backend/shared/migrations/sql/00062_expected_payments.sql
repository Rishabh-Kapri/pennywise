-- +goose Up
-- Money someone expects to get back: a refund, a reimbursement or money lent.
-- It's a record of what to watch for and never touches balances or budgets.
CREATE TABLE expected_payments (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 budget_id uuid NOT NULL REFERENCES budgets(id) ON DELETE CASCADE,
 kind text NOT NULL CHECK (kind IN ('refund','reimbursement','lent')),
 -- Who owes it, as the user writes it.
 party text NOT NULL,
 amount numeric(14,2) NOT NULL CHECK (amount>0),
 due_date date,
 note text NOT NULL DEFAULT '',
 -- The purchase or payment this is about.
 transaction_id uuid REFERENCES transactions(id) ON DELETE CASCADE,
 -- The user stopped expecting the rest.
 closed_at timestamptz,
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX expected_payments_budget ON expected_payments(budget_id);
CREATE INDEX expected_payments_transaction ON expected_payments(transaction_id);

-- A posted transaction settles at most one expected payment, so it's never
-- counted twice. The amount is read from the transaction, so an edit or a
-- deletion there is picked up here.
CREATE TABLE expected_payment_matches (
 transaction_id uuid PRIMARY KEY REFERENCES transactions(id) ON DELETE CASCADE,
 expected_id uuid NOT NULL REFERENCES expected_payments(id) ON DELETE CASCADE,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX expected_payment_matches_expected ON expected_payment_matches(expected_id);

-- +goose Down
DROP TABLE expected_payment_matches;
DROP TABLE expected_payments;
