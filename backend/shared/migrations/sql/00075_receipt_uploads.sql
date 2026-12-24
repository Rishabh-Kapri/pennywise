-- +goose Up
-- Bills added on their own, not to a payment. Each is read, then becomes a
-- transaction or joins one that is already there. Until it does (or when
-- something on it couldn't be read) only the person who added it sees it.
-- Deleting the document it became deletes the row.
CREATE TABLE receipt_uploads (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 budget_id uuid NOT NULL REFERENCES budgets(id) ON DELETE CASCADE,
 -- what it was paid from; bills rarely say
 account_id uuid NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
 uploaded_by uuid NOT NULL REFERENCES auth_users(id) ON DELETE CASCADE,
 mime_type text NOT NULL,
 size_bytes bigint NOT NULL,
 storage_path text NOT NULL,
 -- of the files as they were added, to notice the same bill twice
 content_hash text NOT NULL,
 -- the job reading it, so one that finishes late can't replace a newer one's
 job_id uuid,
 receipt jsonb,
 -- why it waits for a person, in words
 problem text NOT NULL DEFAULT '',
 transaction_id uuid REFERENCES transactions(id) ON DELETE CASCADE,
 document_id uuid REFERENCES transaction_documents(id) ON DELETE CASCADE,
 -- it joined a payment that was already there
 matched boolean NOT NULL DEFAULT false,
 -- cleared from the list of recent bills
 hidden boolean NOT NULL DEFAULT false,
 requested_at timestamptz NOT NULL DEFAULT now(),
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX receipt_uploads_open_idx ON receipt_uploads (budget_id, uploaded_by, created_at DESC) WHERE NOT hidden;
CREATE INDEX receipt_uploads_hash_idx ON receipt_uploads (budget_id, content_hash);
CREATE INDEX receipt_uploads_document_idx ON receipt_uploads (document_id);

-- +goose Down
DROP TABLE receipt_uploads;
