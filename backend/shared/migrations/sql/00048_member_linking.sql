-- +goose Up
ALTER TABLE budget_invites ADD COLUMN person_id uuid,
    ADD FOREIGN KEY (budget_id,person_id) REFERENCES budget_people(budget_id,id);
CREATE UNIQUE INDEX budget_invites_open_person ON budget_invites(budget_id,person_id)
    WHERE person_id IS NOT NULL AND accepted_at IS NULL AND declined_at IS NULL AND revoked_at IS NULL;

-- Before this migration every login-backed person was created automatically.
ALTER TABLE budget_people ADD COLUMN automatic boolean NOT NULL DEFAULT false;
UPDATE budget_people SET automatic=true WHERE user_id IS NOT NULL;
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION add_household_member() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO budget_people(budget_id,user_id,name,automatic)
    VALUES(NEW.budget_id,NEW.user_id,household_member_name(NEW.user_id,NEW.role),true)
    ON CONFLICT (budget_id,user_id) DO NOTHING;
    RETURN NULL;
END $$;
-- +goose StatementEnd

DROP TRIGGER audit_people ON budget_people;
CREATE TRIGGER audit_people AFTER INSERT OR UPDATE OR DELETE ON budget_people
FOR EACH ROW EXECUTE FUNCTION capture_audit_history('name','user_id');

-- +goose Down
DROP TRIGGER audit_people ON budget_people;
CREATE TRIGGER audit_people AFTER INSERT OR UPDATE ON budget_people
FOR EACH ROW EXECUTE FUNCTION capture_audit_history('name');
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION add_household_member() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO budget_people(budget_id,user_id,name)
    VALUES(NEW.budget_id,NEW.user_id,household_member_name(NEW.user_id,NEW.role))
    ON CONFLICT (budget_id,user_id) DO NOTHING;
    RETURN NULL;
END $$;
-- +goose StatementEnd
ALTER TABLE budget_people DROP COLUMN automatic;
ALTER TABLE budget_invites DROP COLUMN person_id;
