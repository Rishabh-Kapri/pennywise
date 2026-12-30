-- +goose Up
-- Whether a receipt is read as soon as it's attached to a payment.
ALTER TABLE budgets ADD COLUMN read_receipts BOOLEAN NOT NULL DEFAULT true;

-- +goose Down
ALTER TABLE budgets DROP COLUMN read_receipts;
