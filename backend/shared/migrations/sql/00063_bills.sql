-- +goose Up
-- A 'track' rule books nothing. It expects a payment that arrives from the
-- bank, and its occurrences become bills.
ALTER TABLE recurring_transactions
 ADD COLUMN mode text NOT NULL DEFAULT 'create' CHECK (mode IN ('create','track')),
 ADD COLUMN autopay boolean NOT NULL DEFAULT false,
 ADD COLUMN subscription boolean NOT NULL DEFAULT false;

-- One row per bill and period. The rule's estimate, what the biller asked for
-- and the payment all sit on it, so the expense is counted once.
CREATE TABLE bills (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 budget_id uuid NOT NULL REFERENCES budgets(id) ON DELETE CASCADE,
 rule_id uuid REFERENCES recurring_transactions(id) ON DELETE SET NULL,
 -- The rule's occurrence. due_date can move when the bill arrives.
 period date NOT NULL,
 party text NOT NULL,
 payee_id uuid REFERENCES payees(id) ON DELETE SET NULL,
 -- The account that pays it, when known.
 account_id uuid REFERENCES accounts(id) ON DELETE SET NULL,
 due_date date NOT NULL,
 estimate numeric(14,2),
 billed numeric(14,2),
 autopay boolean NOT NULL DEFAULT false,
 transaction_id uuid UNIQUE REFERENCES transactions(id) ON DELETE SET NULL,
 -- Debits the user said didn't pay it.
 refused uuid[] NOT NULL DEFAULT '{}',
 -- Set when the user said so, without a matching payment.
 closed text CHECK (closed IN ('paid','dismissed')),
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE (rule_id,period),
 CHECK (coalesce(billed,estimate)>0)
);
CREATE INDEX bills_budget ON bills(budget_id,due_date);

-- Payees the user doesn't want tracked, so the question is asked once.
CREATE TABLE recurring_dismissals (
 payee_id uuid PRIMARY KEY REFERENCES payees(id) ON DELETE CASCADE,
 budget_id uuid NOT NULL REFERENCES budgets(id) ON DELETE CASCADE,
 created_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE recurring_dismissals;
DROP TABLE bills;
DELETE FROM recurring_transactions WHERE mode='track';
ALTER TABLE recurring_transactions DROP COLUMN mode, DROP COLUMN autopay, DROP COLUMN subscription;
