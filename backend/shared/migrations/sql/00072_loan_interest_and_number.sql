-- +goose Up
-- Some lenders charge interest for each calendar month, whatever day the EMI is
-- due; others from one EMI date to the next.
ALTER TABLE loan_metadata ADD COLUMN interest_by_month boolean NOT NULL DEFAULT false;

-- Kept out of loan_metadata because the chat agent can read that table.
CREATE TABLE loan_numbers (
 account_id uuid PRIMARY KEY REFERENCES loan_metadata(account_id) ON DELETE CASCADE,
 number text NOT NULL CHECK (number<>'')
);

-- +goose Down
DROP TABLE loan_numbers;
ALTER TABLE loan_metadata DROP COLUMN interest_by_month;
