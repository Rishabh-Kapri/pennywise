-- +goose Up
ALTER TABLE monthly_budgets ADD COLUMN version bigint NOT NULL DEFAULT 1;

CREATE TABLE audit_operations (
    id uuid PRIMARY KEY,
    budget_id uuid NOT NULL,
    operation_type text NOT NULL,
    actor_type text NOT NULL,
    actor_user_id uuid,
    source text NOT NULL,
    reverses_operation_id uuid,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (budget_id,id),
    UNIQUE (budget_id,reverses_operation_id),
    FOREIGN KEY (budget_id,reverses_operation_id) REFERENCES audit_operations(budget_id,id)
);
CREATE INDEX audit_feed ON audit_operations(budget_id,created_at DESC,id DESC);
CREATE TABLE audit_history (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    budget_id uuid NOT NULL,
    operation_id uuid NOT NULL,
    entity_type text NOT NULL,
    entity_id uuid NOT NULL,
    entity_version bigint NOT NULL,
    action text NOT NULL CHECK (action IN ('CREATE','UPDATE','DELETE')),
    category_id uuid,
    month text,
    changes jsonb NOT NULL,
    FOREIGN KEY (budget_id,operation_id) REFERENCES audit_operations(budget_id,id)
);
CREATE INDEX audit_by_operation ON audit_history(budget_id,operation_id,id);
CREATE INDEX audit_by_entity ON audit_history(budget_id,entity_type,entity_id,entity_version);

-- +goose StatementBegin
CREATE FUNCTION audit_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'Audit records are append only';
END $$;
-- +goose StatementEnd
CREATE TRIGGER audit_operations_immutable BEFORE UPDATE OR DELETE ON audit_operations
FOR EACH ROW EXECUTE FUNCTION audit_immutable();
CREATE TRIGGER audit_history_immutable BEFORE UPDATE OR DELETE ON audit_history
FOR EACH ROW EXECUTE FUNCTION audit_immutable();

-- +goose StatementBegin
CREATE FUNCTION bump_assignment_version() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    NEW.version := OLD.version + (NEW.budgeted IS DISTINCT FROM OLD.budgeted)::int;
    RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER assignment_version BEFORE UPDATE ON monthly_budgets
FOR EACH ROW EXECUTE FUNCTION bump_assignment_version();

-- +goose StatementBegin
CREATE FUNCTION capture_audit_history() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    op uuid := nullif(current_setting('pennywise.operation_id', true),'')::uuid;
    prev jsonb := CASE WHEN TG_OP = 'INSERT' THEN '{}'::jsonb ELSE to_jsonb(OLD) END;
    curr jsonb := CASE WHEN TG_OP = 'DELETE' THEN '{}'::jsonb ELSE to_jsonb(NEW) END;
    item jsonb := CASE WHEN TG_OP = 'DELETE' THEN prev ELSE curr END;
    diff jsonb := '{}';
    field text;
    change jsonb;
    kind text := CASE TG_OP WHEN 'INSERT' THEN 'CREATE' ELSE TG_OP END;
    cat uuid;
    period text;
BEGIN
    -- Legacy writers are migrated incrementally. Never infer a user from a budget owner.
    IF op IS NULL THEN RETURN NULL; END IF;
    IF TG_TABLE_NAME = 'monthly_budgets' THEN
        cat := (item->>'category_id')::uuid;
        period := item->>'month';
    ELSIF curr->>'deleted' = 'true' AND prev->>'deleted' IS DISTINCT FROM 'true' THEN
        kind := 'DELETE';
    END IF;
    FOREACH field IN ARRAY TG_ARGV LOOP
        IF (prev->field) IS NOT DISTINCT FROM (curr->field) THEN CONTINUE; END IF;
        IF field = 'budgeted' AND current_setting('pennywise.assignment_mode',true) = 'increment' THEN
            change := jsonb_build_object('type','increment','result',NEW.budgeted,
                'delta',NEW.budgeted - coalesce((prev->>field)::numeric,0));
        ELSE
            change := jsonb_build_object('type','set','from',prev->field,'to',curr->field);
        END IF;
        diff := diff || jsonb_build_object(field,change);
    END LOOP;
    IF diff <> '{}'::jsonb THEN
        INSERT INTO audit_history(budget_id,operation_id,entity_type,entity_id,entity_version,action,category_id,month,changes)
        VALUES ((item->>'budget_id')::uuid,op,TG_TABLE_NAME,(item->>'id')::uuid,(item->>'version')::bigint,kind,cat,period,diff);
    END IF;
    RETURN NULL;
END $$;
-- +goose StatementEnd
CREATE TRIGGER audit_assignments AFTER INSERT OR UPDATE OR DELETE ON monthly_budgets
FOR EACH ROW EXECUTE FUNCTION capture_audit_history('budgeted');
CREATE TRIGGER audit_transactions AFTER INSERT OR UPDATE OR DELETE ON transactions
FOR EACH ROW EXECUTE FUNCTION capture_audit_history('amount','category_id','account_id','payee_id','date','status','tag_ids','deleted','transfer_account_id','transfer_transaction_id','note');

-- +goose Down
DROP TRIGGER audit_transactions ON transactions;
DROP TRIGGER audit_assignments ON monthly_budgets;
DROP TRIGGER assignment_version ON monthly_budgets;
DROP FUNCTION capture_audit_history(), bump_assignment_version();
DROP TABLE audit_history, audit_operations;
DROP FUNCTION audit_immutable();
ALTER TABLE monthly_budgets DROP COLUMN version;
