# Sourced by deploy.sh. Never put personal data in the public staging template.
# Stream the archive through the host so the container needs no file mounts.
pg_copy_tool() {
  if [[ -n "${PG_COPY_IMAGE:-}" ]]; then
    docker run --rm -i --network host -e PGPASSWORD "$PG_COPY_IMAGE" "$@"
  else
    "$@"
  fi
}

restore_sections() {
  local db="$1" dump="$2"; shift 2
  PGPASSWORD="$(pg_password)" pg_copy_tool pg_restore --exit-on-error --no-owner --no-acl "$@" \
    -h localhost -p "$PG_LOCAL_PORT" -U postgres -d "$db" < "$dump"
}

private_clone() (
  set -euo pipefail
  local load="${DB_NAME}_load" dump table
  [[ "$DB_NAME" == pwpriv_* ]] || die "invalid private database"
  : "${DEV_DATABASE_URL:?missing dev source}" "${PREVIEW_SOURCE_EMAIL:?missing source email}"
  dump=$(mktemp)
  trap 'rm -f "$dump"; drop_db "$load"' EXIT
  local excludes=()
  # History survives budget deletion, so start previews with empty audit tables.
  for table in audit_history audit_operations api_keys refresh_sessions device_push_tokens mail_connections account_statement_passwords \
      jobs job_events job_schedules user_llm_providers user_llm_models budget_pipeline_steps llm_usage llm_requests budget_invites agent_connections; do
    excludes+=("--exclude-table-data=public.$table")
  done
  log "copying dev into an unpublished database"
  pg_copy_tool pg_dump --dbname "$DEV_DATABASE_URL" --format=custom --no-owner --no-acl "${excludes[@]}" > "$dump"
  drop_db "$load"
  psql_staging postgres -c "CREATE DATABASE \"$load\""
  restore_sections "$load" "$dump" --section=pre-data --section=data
  # Loan splits point at the operation that saved them. Stand in for those
  # before the foreign keys are added, without copying any history.
  psql_staging "$load" <<'SQL'
SELECT to_regclass('public.loan_splits') IS NOT NULL AS has_splits \gset
\if :has_splits
INSERT INTO public.audit_operations (id,budget_id,operation_type,actor_type,source)
SELECT DISTINCT operation_id,budget_id,'PREVIEW_COPY','SYSTEM','SYSTEM' FROM public.loan_splits;
\endif
SQL
  restore_sections "$load" "$dump" --section=post-data
  PREVIEW_SOURCE_EMAIL="$PREVIEW_SOURCE_EMAIL" psql_staging "$load" -f "$REPO_ROOT/scripts/staging/private-demo.sql"
  migrate_db "$load"
  # Rename both databases in one transaction. A failed restore or migration
  # leaves the current preview untouched.
  local old="${DB_NAME}_old"
  drop_db "$old"
  if db_exists "$DB_NAME"; then
    psql_staging postgres <<SQL
SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname='$DB_NAME';
BEGIN;
ALTER DATABASE "$DB_NAME" RENAME TO "$old";
ALTER DATABASE "$load" RENAME TO "$DB_NAME";
COMMIT;
SQL
    drop_db "$old"
  else
    psql_staging postgres -c "ALTER DATABASE \"$load\" RENAME TO \"$DB_NAME\""
  fi
)
