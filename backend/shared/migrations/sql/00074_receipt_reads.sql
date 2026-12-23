-- +goose Up
-- What was read off a transaction's receipts, for suggesting how to split it.
-- One reading a transaction, replaced by the next. receipt and error are both
-- NULL while it is being read. document_ids are the files it was read from:
-- only someone who can open all of them may see it.
CREATE TABLE receipt_reads (
 transaction_id uuid PRIMARY KEY REFERENCES transactions(id) ON DELETE CASCADE,
 budget_id uuid NOT NULL REFERENCES budgets(id) ON DELETE CASCADE,
 document_ids uuid[] NOT NULL,
 -- who asked: the files are fetched with their access, not a service's
 requested_by uuid NOT NULL REFERENCES auth_users(id) ON DELETE CASCADE,
 -- the job doing the reading, so one that finishes late can't replace a newer one's
 job_id uuid,
 receipt jsonb,
 error text,
 requested_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX receipt_reads_documents_idx ON receipt_reads USING gin (document_ids);

-- +goose Down
DROP TABLE receipt_reads;
