-- +goose Up
-- +goose StatementBegin
--
-- The agent's row-level security reads app.budget_id. Any role may call
-- set_config, even inside a read-only transaction, so agent SQL could point
-- app.budget_id at another budget and read it:
--
--   WITH s AS MATERIALIZED (SELECT set_config('app.budget_id', '<uuid>', true) v)
--   SELECT t.* FROM s CROSS JOIN LATERAL (SELECT * FROM transactions WHERE s.v IS NOT NULL) t
--
-- Cipher now sets the budget with SET LOCAL, a command a single SELECT can't
-- issue, so set_config is taken away from every role but the application's.
-- Session advisory locks go too: one taken by agent SQL outlives its
-- transaction on a pooled connection and blocks LockForDedupe for that
-- connection's lifetime. Transaction-level advisory locks stay, since they end
-- with the agent's read-only transaction.
--
-- Revoking on pg_catalog functions needs the function owner (a superuser).
-- Without that this warns instead of failing, and cipher refuses to register
-- execute_sql while the agent role can still call set_config.
DO $$
DECLARE
    fn text;
BEGIN
    FOREACH fn IN ARRAY ARRAY[
        'pg_catalog.set_config(text, text, boolean)',
        'pg_catalog.pg_advisory_lock(bigint)',
        'pg_catalog.pg_advisory_lock(integer, integer)',
        'pg_catalog.pg_advisory_lock_shared(bigint)',
        'pg_catalog.pg_advisory_lock_shared(integer, integer)',
        'pg_catalog.pg_try_advisory_lock(bigint)',
        'pg_catalog.pg_try_advisory_lock(integer, integer)',
        'pg_catalog.pg_try_advisory_lock_shared(bigint)',
        'pg_catalog.pg_try_advisory_lock_shared(integer, integer)'
    ]
    LOOP
        BEGIN
            EXECUTE format('REVOKE EXECUTE ON FUNCTION %s FROM PUBLIC', fn);
            EXECUTE format('GRANT EXECUTE ON FUNCTION %s TO %I', fn, current_user);
        EXCEPTION WHEN insufficient_privilege THEN
            RAISE WARNING 'cannot revoke % from PUBLIC (needs a superuser); '
                'agent execute_sql stays disabled until this is run by one', fn;
        END;
    END LOOP;
END
$$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DO $$
DECLARE
    fn text;
BEGIN
    FOREACH fn IN ARRAY ARRAY[
        'pg_catalog.set_config(text, text, boolean)',
        'pg_catalog.pg_advisory_lock(bigint)',
        'pg_catalog.pg_advisory_lock(integer, integer)',
        'pg_catalog.pg_advisory_lock_shared(bigint)',
        'pg_catalog.pg_advisory_lock_shared(integer, integer)',
        'pg_catalog.pg_try_advisory_lock(bigint)',
        'pg_catalog.pg_try_advisory_lock(integer, integer)',
        'pg_catalog.pg_try_advisory_lock_shared(bigint)',
        'pg_catalog.pg_try_advisory_lock_shared(integer, integer)'
    ]
    LOOP
        BEGIN
            EXECUTE format('GRANT EXECUTE ON FUNCTION %s TO PUBLIC', fn);
        EXCEPTION WHEN insufficient_privilege THEN
            RAISE WARNING 'cannot grant % to PUBLIC (needs a superuser)', fn;
        END;
    END LOOP;
END
$$;
-- +goose StatementEnd
