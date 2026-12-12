#!/usr/bin/env bash
# Rebuild the staging template database from a fresh copy of the Railway dev DB.
# Every preview database is cloned from it (deploy.sh), so run this when you
# want previews to start from newer dev data.
#
#   scripts/staging/refresh-base-db.sh [--reset-dev]
#
#   --reset-dev   also re-clone the dev staging env's database (pennywise_staging)
#
# Existing preview databases keep their copy; redeploy one with RESET_DB=1 to
# give it the new data.
#
# The dev URL comes from $DEV_DATABASE_URL (the *public* proxy URL), else the
# Railway CLI (DATABASE_PUBLIC_URL of $RAILWAY_PG_SERVICE in $RAILWAY_ENV).
source "$(dirname "$0")/lib.sh"

reset_dev=false
[[ "${1:-}" == "--reset-dev" ]] && reset_dev=true

url="${DEV_DATABASE_URL:-}"
if [[ -z "$url" ]]; then
  command -v railway >/dev/null || die "set DEV_DATABASE_URL or install the Railway CLI"
  url="$(railway variables --service "${RAILWAY_PG_SERVICE:-Postgres}" --environment "${RAILWAY_ENV:-dev}" --kv 2>/dev/null \
    | sed -n 's/^DATABASE_PUBLIC_URL=//p')" || true
  [[ -n "$url" ]] || die "could not read DATABASE_PUBLIC_URL from Railway (railway login + railway link, or set DEV_DATABASE_URL)"
fi
[[ "$url" != *railway.internal* ]] || die "that is Railway's private URL; use the public one (DATABASE_PUBLIC_URL)"
log "source: $(sed -E 's#//[^@]*@#//***@#' <<<"$url")"

dump="$(mktemp)"
start_pg_proxy
trap 'rm -f "$dump"; kill "${_PG_PROXY_PID:-}" 2>/dev/null || true' EXIT

log "dumping dev database"
pg_dump --format=custom --no-owner --no-acl --dbname "$url" --file "$dump"
[[ -s "$dump" ]] || die "dump is empty"

log "recreating $TEMPLATE_DB"
psql_staging postgres -c "drop database if exists \"$TEMPLATE_DB\" with (force)"
psql_staging postgres -c "create database \"$TEMPLATE_DB\""

log "restoring"
# Not --exit-on-error: a newer pg_dump writes settings an older server doesn't
# know (e.g. transaction_timeout); those errors are harmless. The checks below
# catch a restore that really failed.
PGPASSWORD="$(pg_password)" pg_restore --no-owner --no-acl \
  -h localhost -p "$PG_LOCAL_PORT" -U postgres -d "$TEMPLATE_DB" "$dump" 2>&1 \
  | grep -v -E 'transaction_timeout|errors ignored on restore' || true

tables="$(psql_staging "$TEMPLATE_DB" -c "select count(*) from information_schema.tables where table_schema = 'public'")"
version="$(psql_staging "$TEMPLATE_DB" -c "select coalesce(max(version_id), 0) from goose_db_version")"
[[ "$tables" -gt 0 ]] || die "restore produced no tables"
log "template ready: $tables tables, migration $version"

if $reset_dev; then
  names_for dev
  log "re-cloning $DB_NAME for the dev staging env"
  drop_db "$DB_NAME"
  clone_template "$DB_NAME"
  echo "Redeploy dev (scripts/staging/deploy.sh dev) to migrate it and seed the demo user."
fi
