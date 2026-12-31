-- +goose Up
-- Receipts that came by email, each waiting for the bank payment it belongs to.
-- Never a transaction by itself: the bank's own alert is. Once matched it is a
-- document of that payment (transaction_documents.mailbox set, text/plain).
CREATE TABLE emailed_receipts (
 -- Also the id of the document it becomes.
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 budget_id uuid NOT NULL REFERENCES budgets(id) ON DELETE CASCADE,
 source_key text NOT NULL,
 -- Only people who may read this mailbox may see it.
 mailbox text NOT NULL CHECK (mailbox<>''),
 -- Whose mailbox it is: what was bought is remembered as theirs.
 owner uuid NOT NULL REFERENCES auth_users(id) ON DELETE CASCADE,
 receipt jsonb NOT NULL,
 party text NOT NULL,
 amount numeric(14,2) NOT NULL CHECK (amount>0),
 bought_on date NOT NULL,
 -- The email as text, in the document store.
 size_bytes bigint NOT NULL,
 storage_path text NOT NULL,
 transaction_id uuid REFERENCES transactions(id) ON DELETE SET NULL,
 -- matched, or dismissed when transaction_id is NULL
 settled_at timestamptz,
 created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE (budget_id,source_key)
);
CREATE INDEX emailed_receipts_waiting ON emailed_receipts(budget_id,bought_on) WHERE settled_at IS NULL;

-- +goose Down
DELETE FROM transaction_documents d USING emailed_receipts e WHERE d.id=e.id;
DROP TABLE emailed_receipts;
