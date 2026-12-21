-- +goose Up
ALTER TABLE mail_connections ADD COLUMN connected_by uuid REFERENCES auth_users(id);
UPDATE mail_connections c SET connected_by=b.user_id FROM budgets b WHERE b.id=c.budget_ids[1];
-- Preserve ownership for historical messages after disconnect.
CREATE TABLE mailbox_links (
 budget_id uuid REFERENCES budgets(id) ON DELETE CASCADE,
 account text NOT NULL,
 user_id uuid NOT NULL REFERENCES auth_users(id),
 PRIMARY KEY(budget_id,account)
);
INSERT INTO mailbox_links SELECT b.id,c.account,b.user_id FROM mail_connections c
 JOIN budgets b ON b.id=ANY(c.budget_ids) WHERE b.user_id IS NOT NULL AND c.deleted_at IS NULL;
-- +goose StatementBegin
CREATE FUNCTION sync_member_mailboxes() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='UPDATE' AND NEW.role IN ('owner','editor') THEN RETURN NULL; END IF;
 UPDATE mail_connections SET budget_ids=array_remove(budget_ids,OLD.budget_id),
 credentials=CASE WHEN cardinality(budget_ids)=1 THEN ''::bytea ELSE credentials END,
 deleted_at=CASE WHEN cardinality(budget_ids)=1 THEN now() ELSE deleted_at END
 WHERE connected_by=OLD.user_id AND OLD.budget_id=ANY(budget_ids) AND deleted_at IS NULL;
 UPDATE document_sharing SET shared=false,version=version+1 WHERE budget_id=OLD.budget_id AND user_id=OLD.user_id AND shared;
 RETURN NULL;
END $$;
-- +goose StatementEnd
CREATE TRIGGER detach_member_mailboxes AFTER DELETE OR UPDATE OF role ON budget_members
 FOR EACH ROW EXECUTE FUNCTION sync_member_mailboxes();
-- +goose Down
DROP TRIGGER detach_member_mailboxes ON budget_members;
DROP FUNCTION sync_member_mailboxes();
DROP TABLE mailbox_links;
ALTER TABLE mail_connections DROP COLUMN connected_by;
