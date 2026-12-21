-- +goose Up
CREATE TABLE transfer_dismissals (
 budget_id uuid REFERENCES budgets(id) ON DELETE CASCADE,
 debit_id uuid REFERENCES transactions(id) ON DELETE CASCADE,
 credit_id uuid REFERENCES transactions(id) ON DELETE CASCADE,
 debit_version bigint NOT NULL,
 credit_version bigint NOT NULL,
 PRIMARY KEY (budget_id,debit_id,credit_id)
);
-- +goose Down
DROP TABLE transfer_dismissals;
