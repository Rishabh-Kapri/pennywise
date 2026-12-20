-- +goose Up
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION capture_audit_history() RETURNS trigger LANGUAGE plpgsql AS $$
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
        -- Maintenance and legacy writers have no authenticated actor.
        -- Group their changes within this transaction, separately per budget.
        IF op IS NULL THEN
            op := nullif(current_setting('pennywise.fallback_'||replace(item->>'budget_id','-',''),true),'')::uuid;
            IF op IS NULL THEN
                op := gen_random_uuid();
                INSERT INTO audit_operations(id,budget_id,operation_type,actor_type,source)
                VALUES (op,(item->>'budget_id')::uuid,'DATABASE_WRITE','SYSTEM','DATABASE');
                PERFORM set_config('pennywise.fallback_'||replace(item->>'budget_id','-',''),op::text,true);
            END IF;
        END IF;
        INSERT INTO audit_history(budget_id,operation_id,entity_type,entity_id,entity_version,action,category_id,month,changes)
        VALUES ((item->>'budget_id')::uuid,op,TG_TABLE_NAME,(item->>'id')::uuid,(item->>'version')::bigint,kind,cat,period,diff);
    END IF;
    RETURN NULL;
END $$;
-- +goose StatementEnd
DROP TRIGGER audit_transactions ON transactions;
CREATE TRIGGER audit_transactions AFTER INSERT OR UPDATE OR DELETE ON transactions
FOR EACH ROW EXECUTE FUNCTION capture_audit_history('amount','category_id','account_id','payee_id','date','status','tag_ids','deleted','transfer_account_id','transfer_transaction_id','note','location_lat','location_lng','location_name','location_source');

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION capture_audit_history() RETURNS trigger LANGUAGE plpgsql AS $$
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
DROP TRIGGER audit_transactions ON transactions;
CREATE TRIGGER audit_transactions AFTER INSERT OR UPDATE OR DELETE ON transactions
FOR EACH ROW EXECUTE FUNCTION capture_audit_history('amount','category_id','account_id','payee_id','date','status','tag_ids','deleted','transfer_account_id','transfer_transaction_id','note');

