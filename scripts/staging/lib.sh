# Shared helpers for scripts/staging/*.sh. Source it; don't run it.
#
# Naming, for a branch B:
#   dev       -> apps pennywise-{api,cipher,web}-staging, database pennywise_staging
#   anything  -> apps pwp-<slug>-<hash>-{api,cipher,web}, database pwp_<slug>_<hash>
# The hash keeps two branches that slug the same apart. App names are global on
# Fly, hence the prefix.

set -euo pipefail

PG_APP="${STAGING_PG_APP:-pennywise-staging-postgres}"
TEMPLATE_DB="${STAGING_TEMPLATE_DB:-pennywise_template}"
FLY_ORG="${FLY_ORG:-personal}"
FLY_REGION="${FLY_REGION:-sin}"
PG_LOCAL_PORT="${STAGING_PG_LOCAL_PORT:-15432}"

REPO_ROOT="$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)"

die() { echo "error: $*" >&2; exit 1; }
log() { echo "==> $*" >&2; }

# names_for BRANCH: sets APP_API APP_CIPHER APP_WEB DB_NAME
names_for() {
  local branch="$1"
  [[ -n "$branch" ]] || die "no branch given"
  case "$branch" in
    master|main) die "refusing to touch production branch '$branch'" ;;
  esac
  if [[ "$branch" == "dev" ]]; then
    APP_API=pennywise-api-staging
    APP_CIPHER=pennywise-cipher-staging
    APP_WEB=pennywise-web-staging
    DB_NAME=pennywise_staging
    return
  fi
  local slug hash
  slug="$(printf '%s' "$branch" | tr '[:upper:]' '[:lower:]' | sed -E 's/[^a-z0-9]+/-/g; s/^-+//; s/-+$//' | cut -c1-28 | sed -E 's/-+$//')"
  hash="$(printf '%s' "$branch" | sha1sum | cut -c1-6)"
  APP_API="pwp-${slug}-${hash}-api"
  APP_CIPHER="pwp-${slug}-${hash}-cipher"
  APP_WEB="pwp-${slug}-${hash}-web"
  DB_NAME="pwp_${slug//-/_}_${hash}"
}

app_exists() { flyctl status --app "$1" >/dev/null 2>&1; }

ensure_app() {
  local app="$1"
  if app_exists "$app"; then return 1; fi
  log "creating Fly app $app"
  flyctl apps create "$app" --org "$FLY_ORG" >/dev/null
  return 0
}

# The staging Postgres superuser password, read from the Postgres machine itself
# so the only credential callers need is a Fly token.
# load_pg_password sets it once in this shell; call it before any $(pg_password),
# which runs in a subshell and so cannot cache.
load_pg_password() {
  [[ -z "${_PG_PASSWORD:-}" ]] || return 0
  _PG_PASSWORD="${STAGING_PG_PASSWORD:-}"
  [[ -z "$_PG_PASSWORD" ]] || return 0
  local attempt
  for attempt in 1 2 3; do
    log "reading Postgres credentials from $PG_APP (attempt $attempt/3)"
    if _PG_PASSWORD="$(flyctl ssh console --app "$PG_APP" -C 'printenv POSTGRES_PASSWORD' | tr -d '\r\n')" && [[ -n "$_PG_PASSWORD" ]]; then
      return 0
    fi
    _PG_PASSWORD=
    if [[ "$attempt" != 3 ]]; then sleep 3; fi
  done
  die "could not read POSTGRES_PASSWORD from $PG_APP. Check Fly SSH access or set STAGING_PG_PASSWORD."
}
pg_password() { load_pg_password; printf '%s' "$_PG_PASSWORD"; }

# URL the Fly apps use, over the private network.
internal_db_url() {
  printf 'postgres://postgres:%s@%s.internal:5432/%s?sslmode=disable' "$(pg_password)" "$PG_APP" "$1"
}

# Opens a local tunnel to the staging Postgres for psql / migrations. Closed on exit.
start_pg_proxy() {
  if [[ -n "${_PG_PROXY_PID:-}" ]]; then return; fi
  load_pg_password
  log "opening tunnel to $PG_APP on localhost:$PG_LOCAL_PORT"
  flyctl proxy "$PG_LOCAL_PORT:5432" --app "$PG_APP" >/dev/null &
  _PG_PROXY_PID=$!
  trap 'kill "$_PG_PROXY_PID" 2>/dev/null || true' EXIT
  local i
  for i in $(seq 1 30); do
    if PGPASSWORD="$(pg_password)" psql -h localhost -p "$PG_LOCAL_PORT" -U postgres -d postgres -Atqc 'select 1' >/dev/null 2>&1; then
      return
    fi
    sleep 1
  done
  die "tunnel to $PG_APP did not come up"
}

local_db_url() {
  printf 'postgres://postgres:%s@localhost:%s/%s?sslmode=disable' "$(pg_password)" "$PG_LOCAL_PORT" "$1"
}

psql_staging() {
  local db="$1"; shift
  PGPASSWORD="$(pg_password)" psql -h localhost -p "$PG_LOCAL_PORT" -U postgres -d "$db" -v ON_ERROR_STOP=1 -Atq "$@"
}

db_exists() {
  [[ "$(psql_staging postgres -c "select 1 from pg_database where datname = '$1'")" == "1" ]]
}

# Clones the template into DB. The template must have no open connections;
# nothing but refresh-base-db.sh ever connects to it.
clone_template() {
  local db="$1"
  db_exists "$TEMPLATE_DB" || die "template database $TEMPLATE_DB is missing: run scripts/staging/refresh-base-db.sh first"
  log "creating database $db from $TEMPLATE_DB"
  psql_staging postgres -c "select pg_terminate_backend(pid) from pg_stat_activity where datname = '$TEMPLATE_DB' and pid <> pg_backend_pid()" >/dev/null
  psql_staging postgres -c "create database \"$db\" template \"$TEMPLATE_DB\""
}

drop_db() {
  local db="$1"
  [[ "$db" != "$TEMPLATE_DB" && "$db" != postgres && "$db" != template* ]] || die "refusing to drop $db"
  psql_staging postgres -c "drop database if exists \"$db\" with (force)"
}

# A manual personal preview never shares apps, credentials or data with the
# automatic PR preview, even on the same branch.
private_names_for() {
  [[ "$1" != dev ]] || die "use a feature branch for a private preview"
  names_for "$1"
  APP_API="pwpriv-${APP_API#pwp-}"
  APP_WEB="pwpriv-${APP_WEB#pwp-}"
  DB_NAME="pwpriv_${DB_NAME#pwp_}"
}
