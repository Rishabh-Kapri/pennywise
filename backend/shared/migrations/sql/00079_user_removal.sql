-- +goose Up
-- Cascades themselves produce final audit events. Only after a budget has
-- been physically removed may its entire history be purged in the same txn.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION audit_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP='DELETE' AND current_setting('pennywise.removing_user',true)='on'
       AND NOT EXISTS (SELECT FROM budgets WHERE id=OLD.budget_id) THEN
        RETURN OLD;
    END IF;
    RAISE EXCEPTION 'Audit records are append only';
END $$;
-- +goose StatementEnd

-- A disk unlink cannot commit atomically with the database.
CREATE TABLE pending_file_deletions (storage_path text PRIMARY KEY);

-- +goose Down
DROP TABLE pending_file_deletions;
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION audit_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'Audit records are append only';
END $$;
-- +goose StatementEnd
