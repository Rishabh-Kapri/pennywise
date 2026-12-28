-- +goose Up
-- The PDFs of bills that came by email, kept so a bill outlives its email.
-- Bodies are in the document store under storage_path.
CREATE TABLE bill_files (
 -- Also the id of the transaction_documents row it becomes once the bill is paid.
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 budget_id uuid NOT NULL REFERENCES budgets(id) ON DELETE CASCADE,
 -- Reading a message again can replace its bill; the file is then put on the new one.
 bill_id uuid REFERENCES bills(id) ON DELETE SET NULL,
 -- The message it came from, and its place among that message's PDFs.
 source_key text NOT NULL,
 position smallint NOT NULL,
 -- Only people who may read this mailbox may open it.
 mailbox text NOT NULL CHECK (mailbox<>''),
 file_name text NOT NULL,
 size_bytes bigint NOT NULL,
 storage_path text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE (budget_id,source_key,position)
);
CREATE INDEX bill_files_bill ON bill_files(bill_id);

-- Set on a document that came from a bill's email: that mailbox's sharing
-- decides who may open it, and it is never read as a receipt.
ALTER TABLE transaction_documents ADD COLUMN mailbox text NOT NULL DEFAULT '';

-- +goose Down
DELETE FROM transaction_documents WHERE mailbox<>'';
ALTER TABLE transaction_documents DROP COLUMN mailbox;
DROP TABLE bill_files;
