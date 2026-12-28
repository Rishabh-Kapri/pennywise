-- +goose Up
-- Every budget uses the same SQL login. PostgreSQL lets a login see the
-- queries of its other sessions, including literals in those queries.
-- A grant through PUBLIC survives a revoke from the agent role alone.
-- Keep activity available to monitoring roles. On managed databases where
-- the catalog owner must do this separately, cipher refuses free-form SQL
-- until the role check passes.
-- +goose StatementBegin
DO $$
BEGIN
    REVOKE SELECT ON pg_catalog.pg_stat_activity FROM PUBLIC;
    REVOKE EXECUTE ON FUNCTION pg_catalog.pg_stat_get_activity(integer),
        pg_catalog.pg_stat_get_backend_activity(integer) FROM PUBLIC;
    GRANT SELECT ON pg_catalog.pg_stat_activity TO pg_read_all_stats;
    GRANT EXECUTE ON FUNCTION pg_catalog.pg_stat_get_activity(integer),
        pg_catalog.pg_stat_get_backend_activity(integer) TO pg_read_all_stats;
EXCEPTION WHEN insufficient_privilege THEN
    RAISE WARNING 'cannot restrict session activity (needs a superuser); agent execute_sql stays disabled';
END
$$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    REVOKE EXECUTE ON FUNCTION pg_catalog.pg_stat_get_activity(integer),
        pg_catalog.pg_stat_get_backend_activity(integer) FROM pg_read_all_stats;
    REVOKE SELECT ON pg_catalog.pg_stat_activity FROM pg_read_all_stats;
    GRANT EXECUTE ON FUNCTION pg_catalog.pg_stat_get_activity(integer),
        pg_catalog.pg_stat_get_backend_activity(integer) TO PUBLIC;
    GRANT SELECT ON pg_catalog.pg_stat_activity TO PUBLIC;
EXCEPTION WHEN insufficient_privilege THEN
    RAISE WARNING 'cannot restore session activity privileges (needs a superuser)';
END
$$;
-- +goose StatementEnd
