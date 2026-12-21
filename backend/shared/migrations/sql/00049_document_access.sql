-- +goose Up
-- Empty mailbox is the member's statement preference, including manual uploads.
CREATE TABLE document_sharing (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    budget_id uuid NOT NULL REFERENCES budgets(id) ON DELETE CASCADE,
    user_id uuid NOT NULL REFERENCES auth_users(id) ON DELETE CASCADE,
    mailbox text NOT NULL DEFAULT '',
    shared boolean NOT NULL,
    version bigint NOT NULL DEFAULT 1,
    UNIQUE (budget_id,user_id,mailbox)
);
CREATE TRIGGER audit_document_sharing AFTER INSERT OR UPDATE ON document_sharing
FOR EACH ROW EXECUTE FUNCTION capture_audit_history('shared');

ALTER TABLE statement_imports ADD COLUMN imported_by uuid REFERENCES auth_users(id) ON DELETE SET NULL;
ALTER TABLE transaction_sources ADD COLUMN mail_account text NOT NULL DEFAULT '';
ALTER TABLE inbound_messages ADD COLUMN mail_account text NOT NULL DEFAULT '';

-- The queue can live elsewhere. Recover only provenance recorded locally.
UPDATE inbound_messages m SET mail_account=lower(j.payload->'message'->>'mailAccount')
FROM jobs j WHERE j.budget_id=m.budget_id AND j.id=m.report_job_id
 AND j.type='pipeline.report' AND m.source='email' AND j.payload->'message'->>'mailAccount' IS NOT NULL;
UPDATE transaction_sources s SET mail_account=proven.account
FROM (SELECT budget_id,unnest(transaction_ids) AS txn,min(mail_account) AS account
 FROM inbound_messages WHERE source='email' GROUP BY budget_id,txn
 HAVING count(DISTINCT mail_account)=1 AND min(mail_account)<>'') proven
WHERE s.budget_id=proven.budget_id AND s.transaction_id=proven.txn AND s.kind='EMAIL';
-- Gmail imports were restricted to the budget owner's connections.
UPDATE statement_imports i SET imported_by=b.user_id FROM budgets b
 WHERE i.budget_id=b.id AND EXISTS (SELECT FROM jobs j WHERE j.budget_id=i.budget_id
 AND j.type='statement.import' AND j.result->>'importId'=i.id::text);

-- The agent uses its own SQL role and has no member identity.
-- +goose StatementBegin
DO $$
DECLARE cols text;
BEGIN
 IF EXISTS (SELECT FROM pg_roles WHERE rolname='pennywise_agent_ro') THEN
    REVOKE SELECT ON transactions FROM pennywise_agent_ro;
    SELECT string_agg(quote_ident(attname),',') INTO cols FROM pg_attribute
     WHERE attrelid='transactions'::regclass AND attnum>0 AND NOT attisdropped AND attname<>'raw_bank_text';
    EXECUTE format('GRANT SELECT (%s) ON transactions TO pennywise_agent_ro',cols);
 END IF;
END $$;
-- +goose StatementEnd
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
 IF EXISTS (SELECT FROM pg_roles WHERE rolname='pennywise_agent_ro') THEN
    GRANT SELECT ON transactions TO pennywise_agent_ro;
 END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE inbound_messages DROP COLUMN mail_account;
ALTER TABLE transaction_sources DROP COLUMN mail_account;
ALTER TABLE statement_imports DROP COLUMN imported_by;
DROP TABLE document_sharing;
