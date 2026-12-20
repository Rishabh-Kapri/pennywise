-- +goose Up
-- A login may disappear or leave a budget without erasing its financial history.
CREATE TABLE budget_people (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    budget_id uuid NOT NULL REFERENCES budgets(id) ON DELETE CASCADE,
    user_id uuid REFERENCES auth_users(id) ON DELETE SET NULL,
    name text NOT NULL CHECK (length(trim(name)) BETWEEN 1 AND 100),
    version bigint NOT NULL DEFAULT 1,
    UNIQUE (budget_id,id),
    UNIQUE (budget_id,user_id)
);

-- +goose StatementBegin
CREATE FUNCTION household_member_name(uid uuid, member_role budget_role) RETURNS text
LANGUAGE sql STABLE AS $$
    SELECT coalesce((SELECT left(nullif(trim(g.name),''),100)
        FROM auth_providers a JOIN google_provider_users g ON g.id=a.provider_id
          AND g.oauth_client_type=a.oauth_client_type AND NOT g.deleted
        WHERE a.auth_user_id=uid AND a.provider_type='google' AND NOT a.deleted
        ORDER BY g.updated_at DESC LIMIT 1),
        CASE WHEN member_role='owner' THEN 'Budget owner' ELSE 'Member '||left(uid::text,8) END)
$$;
-- +goose StatementEnd
INSERT INTO budget_people(budget_id,user_id,name)
SELECT budget_id,user_id,household_member_name(user_id,role) FROM budget_members;

-- +goose StatementBegin
CREATE FUNCTION add_household_member() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO budget_people(budget_id,user_id,name)
    VALUES(NEW.budget_id,NEW.user_id,household_member_name(NEW.user_id,NEW.role))
    ON CONFLICT (budget_id,user_id) DO NOTHING;
    RETURN NULL;
END $$;
-- +goose StatementEnd
CREATE TRIGGER household_member AFTER INSERT ON budget_members
FOR EACH ROW EXECUTE FUNCTION add_household_member();

ALTER TABLE accounts ADD COLUMN ownership_version bigint NOT NULL DEFAULT 0,
    ADD CONSTRAINT accounts_budget_identity UNIQUE (budget_id,id);
CREATE TABLE account_owners (
    budget_id uuid NOT NULL,
    account_id uuid NOT NULL,
    person_id uuid NOT NULL,
    PRIMARY KEY(account_id,person_id),
    FOREIGN KEY(budget_id,account_id) REFERENCES accounts(budget_id,id) ON DELETE CASCADE,
    FOREIGN KEY(budget_id,person_id) REFERENCES budget_people(budget_id,id) ON DELETE CASCADE
);

ALTER TABLE transactions
    ADD COLUMN person_id uuid,
    ADD COLUMN attribution_type text NOT NULL DEFAULT 'UNKNOWN' CHECK (attribution_type IN ('INDIVIDUAL','JOINT','UNKNOWN')),
    ADD COLUMN attribution_source text CHECK (attribution_source IN ('ACCOUNT_OWNER','MANUAL','RULE','AGENT')),
    ADD CONSTRAINT payer_budget FOREIGN KEY(budget_id,person_id) REFERENCES budget_people(budget_id,id),
    ADD CONSTRAINT payer_type CHECK ((attribution_type='INDIVIDUAL')=(person_id IS NOT NULL)
        AND (attribution_source IS NOT NULL OR attribution_type='UNKNOWN'));

-- All creation paths, including imports and schedules, use the ownership
-- confirmed at posting time. Explicit choices survive later account edits.
-- +goose StatementBegin
CREATE FUNCTION default_transaction_person() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    owners uuid[];
BEGIN
    IF NEW.transfer_account_id IS NOT NULL OR NEW.transfer_transaction_id IS NOT NULL
       OR EXISTS (SELECT FROM budgets WHERE id=NEW.budget_id AND metadata->>'startingBalPayeeId'=NEW.payee_id::text) THEN
        NEW.person_id:=NULL;
        NEW.attribution_type:='UNKNOWN';
        NEW.attribution_source:=NULL;
        RETURN NEW;
    END IF;
    -- Undo restores the stored payer, even if the account has changed owners.
    IF TG_OP='UPDATE' AND EXISTS (
        SELECT FROM audit_operations WHERE budget_id=NEW.budget_id AND operation_type='UNDO'
        AND id=nullif(current_setting('pennywise.operation_id',true),'')::uuid
    ) THEN RETURN NEW; END IF;
    IF TG_OP='UPDATE' AND NEW.account_id IS NOT DISTINCT FROM OLD.account_id
       AND OLD.transfer_account_id IS NULL AND OLD.transfer_transaction_id IS NULL
       AND NOT EXISTS (SELECT FROM budgets WHERE id=OLD.budget_id AND metadata->>'startingBalPayeeId'=OLD.payee_id::text) THEN
        RETURN NEW;
    END IF;
    IF NEW.attribution_source IS NOT NULL AND NEW.attribution_source<>'ACCOUNT_OWNER' THEN RETURN NEW; END IF;
    PERFORM 1 FROM accounts WHERE budget_id=NEW.budget_id AND id=NEW.account_id FOR SHARE;
    SELECT array_agg(person_id) INTO owners FROM account_owners
    WHERE budget_id=NEW.budget_id AND account_id=NEW.account_id;
    NEW.person_id:=CASE WHEN cardinality(owners)=1 THEN owners[1] END;
    NEW.attribution_type:=CASE WHEN owners IS NULL THEN 'UNKNOWN' WHEN cardinality(owners)=1 THEN 'INDIVIDUAL' ELSE 'JOINT' END;
    NEW.attribution_source:=CASE WHEN owners IS NOT NULL THEN 'ACCOUNT_OWNER' END;
    RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER transaction_person BEFORE INSERT OR UPDATE OF account_id,transfer_account_id,transfer_transaction_id,payee_id ON transactions
FOR EACH ROW EXECUTE FUNCTION default_transaction_person();

DROP TRIGGER audit_transactions ON transactions;
CREATE TRIGGER audit_transactions AFTER INSERT OR UPDATE OR DELETE ON transactions
FOR EACH ROW EXECUTE FUNCTION capture_audit_history('amount','category_id','account_id','payee_id','date','status','tag_ids','deleted','transfer_account_id','transfer_transaction_id','note','location_lat','location_lng','location_name','location_source','person_id','attribution_type','attribution_source');
CREATE TRIGGER audit_people AFTER INSERT OR UPDATE ON budget_people
FOR EACH ROW EXECUTE FUNCTION capture_audit_history('name');

-- +goose Down
DROP TRIGGER audit_people ON budget_people;
DROP TRIGGER audit_transactions ON transactions;
CREATE TRIGGER audit_transactions AFTER INSERT OR UPDATE OR DELETE ON transactions
FOR EACH ROW EXECUTE FUNCTION capture_audit_history('amount','category_id','account_id','payee_id','date','status','tag_ids','deleted','transfer_account_id','transfer_transaction_id','note','location_lat','location_lng','location_name','location_source');
DROP TRIGGER transaction_person ON transactions;
DROP FUNCTION default_transaction_person();
ALTER TABLE transactions DROP COLUMN person_id, DROP COLUMN attribution_type, DROP COLUMN attribution_source;
DROP TABLE account_owners;
ALTER TABLE accounts DROP COLUMN ownership_version, DROP CONSTRAINT accounts_budget_identity;
DROP TRIGGER household_member ON budget_members;
DROP FUNCTION add_household_member(), household_member_name(uuid,budget_role);
DROP TABLE budget_people;
