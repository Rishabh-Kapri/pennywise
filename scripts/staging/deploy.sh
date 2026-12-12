#!/usr/bin/env bash
# Deploy one branch to Fly staging: API, cipher and web, on the branch's own
# database (a copy of the staging template, which is the dev DB plus migrations).
#
#   scripts/staging/deploy.sh [BRANCH]      # default: the checked-out branch
#
# Env:
#   RESET_DB=1          drop the branch database and clone it from the template again
#   NEW_SECRETS=1       regenerate the branch's JWT / internal / LLM keys
#   DEMO_OPENROUTER_API_KEY   optional, gives the demo user a working AI model
#   ONLY=api,cipher,web       deploy a subset (database and migrations always run)
#
# Needs: flyctl (logged in, or FLY_API_TOKEN), go, psql, rsync, curl, openssl.
# Deploys what is checked out on disk, built on Fly's remote builders.
source "$(dirname "$0")/lib.sh"

branch="${1:-$(git -C "$REPO_ROOT" rev-parse --abbrev-ref HEAD)}"
names_for "$branch"
only="${ONLY:-api,cipher,web}"
want() { [[ ",$only," == *",$1,"* ]]; }

api_url="https://$APP_API.fly.dev"
cipher_url="https://$APP_CIPHER.fly.dev"
web_url="https://$APP_WEB.fly.dev"
sha="$(git -C "$REPO_ROOT" rev-parse --short HEAD)"

log "branch $branch ($sha) -> $APP_WEB / $APP_API / $APP_CIPHER, database $DB_NAME"

# ── Database ──────────────────────────────────────────────────────────────────
start_pg_proxy
if [[ "${RESET_DB:-}" == 1 ]] && db_exists "$DB_NAME"; then
  log "RESET_DB=1: dropping $DB_NAME"
  drop_db "$DB_NAME"
fi
db_exists "$DB_NAME" || clone_template "$DB_NAME"

log "running migrations on $DB_NAME"
(
  cd "$REPO_ROOT/backend/go-pennywise-api"
  DATABASE_URL="$(local_db_url "$DB_NAME")" GOWORK=off go run ./cmd/migrations up
)

# ── Apps and secrets ──────────────────────────────────────────────────────────
new=0
for app in "$APP_API" "$APP_CIPHER" "$APP_WEB"; do
  if ensure_app "$app"; then new=1; fi
done

db_url="$(internal_db_url "$DB_NAME")"
redis_url="${STAGING_REDIS_URL:-$(flyctl redis status pennywise-api-cache 2>/dev/null | sed -nE 's/.*Private URL[^r]*(redis:[^ ]+).*/\1/p')}"
[[ -n "$redis_url" ]] || die "could not read the staging Redis URL (set STAGING_REDIS_URL)"

has_secret() { flyctl secrets list --app "$1" --json 2>/dev/null | grep -q "\"$2\""; }

shared=(
  "DATABASE_URL=$db_url"
  "JOB_BROKER_URL=$db_url"
  "JOB_STORE_URL=$db_url"
  "REDIS_URL=$redis_url"
)
if [[ "$new" == 1 || "${NEW_SECRETS:-}" == 1 ]] || ! has_secret "$APP_API" JWT_SECRET || ! has_secret "$APP_CIPHER" LLM_CREDENTIALS_KEY; then
  log "generating branch secrets"
  internal_token="$(openssl rand -hex 32)"
  llm_key="$(openssl rand -base64 32)"
  shared+=("INTERNAL_AUTH_TOKEN=$internal_token" "LLM_CREDENTIALS_KEY=$llm_key")
  printf '%s\n' "JWT_SECRET=$(openssl rand -hex 32)" "${shared[@]}" \
    | flyctl secrets import --app "$APP_API" --stage >/dev/null
  printf '%s\n' "${shared[@]}" | flyctl secrets import --app "$APP_CIPHER" --stage >/dev/null
else
  printf '%s\n' "${shared[@]}" | flyctl secrets import --app "$APP_API" --stage >/dev/null
  printf '%s\n' "${shared[@]}" | flyctl secrets import --app "$APP_CIPHER" --stage >/dev/null
fi
if [[ -n "${DEMO_OPENROUTER_API_KEY:-}" ]]; then
  printf 'DEMO_OPENROUTER_API_KEY=%s\n' "$DEMO_OPENROUTER_API_KEY" | flyctl secrets import --app "$APP_API" --stage >/dev/null
fi
# Every service accepts its own INTERNAL_AUTH_TOKEN when SERVICE_TOKENS is unset,
# and both apps share one, so drop leftovers from older setups.
for app in "$APP_API" "$APP_CIPHER"; do
  for stale in SERVICE_TOKENS AGENT_DB_URL; do
    if has_secret "$app" "$stale"; then flyctl secrets unset "$stale" --app "$app" --stage >/dev/null; fi
  done
done

# ── Build contexts ────────────────────────────────────────────────────────────
# Copied out of the checkout so .env files never reach the builder, and so
# vendoring and the nginx swap don't touch the working tree.
build_dir="$(mktemp -d)"
trap 'rm -rf "$build_dir"; kill "${_PG_PROXY_PID:-}" 2>/dev/null || true' EXIT
# Leading "/" anchors a pattern to the copied folder's top: src/**/data must stay.
copy() { rsync -a --exclude node_modules --exclude '.env*' --exclude /dist --exclude /vendor \
  --exclude /playwright-report --exclude /test-results --exclude /data --exclude /data-bkp "$1/" "$2/"; }

deploy_go() { # module config app env...
  local module="$1" config="$2" app="$3"; shift 3
  mkdir -p "$build_dir/backend"
  [[ -d "$build_dir/backend/shared" ]] || copy "$REPO_ROOT/backend/shared" "$build_dir/backend/shared"
  copy "$REPO_ROOT/backend/$module" "$build_dir/backend/$module"
  (cd "$build_dir/backend/$module" && GOWORK=off go mod vendor)
  log "deploying $app"
  local env_args=()
  local kv; for kv in "$@"; do env_args+=(--env "$kv"); done
  flyctl deploy "$build_dir/backend/$module" \
    --app "$app" --config "$REPO_ROOT/ops/staging/$config" \
    --dockerfile "$build_dir/backend/$module/Dockerfile" \
    --remote-only --ha=false --strategy immediate --wait-timeout 5m \
    "${env_args[@]}"
}

if want api; then
  deploy_go go-pennywise-api api.fly.toml "$APP_API" \
    "CIPHER_SERVICE_URL=$cipher_url" "DOMAIN=$APP_WEB.fly.dev" "SERVICE_VERSION=$sha"
fi
if want cipher; then
  deploy_go cipher cipher.fly.toml "$APP_CIPHER" \
    "PENNYWISE_SERVICE_URL=$api_url" "SERVICE_VERSION=$sha"
  # A deploy updates a stopped machine without starting it, and cipher's job
  # worker only runs while its machine is up.
  for id in $(flyctl machines list --app "$APP_CIPHER" -q); do
    flyctl machine start "$id" --app "$APP_CIPHER" >/dev/null 2>&1 || true
  done
fi
if want web; then
  copy "$REPO_ROOT/react-frontend" "$build_dir/web"
  cp "$REPO_ROOT/ops/staging/nginx.conf" "$build_dir/web/nginx.conf"
  log "deploying $APP_WEB"
  flyctl deploy "$build_dir/web" \
    --app "$APP_WEB" --config "$REPO_ROOT/ops/staging/web.fly.toml" \
    --dockerfile "$build_dir/web/Dockerfile" \
    --remote-only --ha=false --strategy immediate --wait-timeout 5m \
    --build-arg VITE_API_URL=/api --build-arg VITE_DEMO_MODE=true \
    --env "API_UPSTREAM=$api_url" --env "API_HOST=$APP_API.fly.dev"
fi

# ── Demo user ─────────────────────────────────────────────────────────────────
# The API seeds the demo user and its budget on first demo login.
if want api; then
  log "seeding the demo user"
  ok=0
  for _ in 1 2 3 4 5 6; do
    if curl --fail --silent --show-error --max-time 60 -X POST "$api_url/api/auth/demo" -o /dev/null; then ok=1; break; fi
    sleep 10
  done
  [[ "$ok" == 1 ]] || die "demo login failed on $api_url"
fi

echo
echo "Preview for $branch ($sha)"
echo "  web:    $web_url   (log in with \"Try demo\")"
echo "  api:    $api_url/api"
echo "  cipher: $cipher_url/api"
echo "  db:     $DB_NAME on $PG_APP"
if [[ -n "${GITHUB_STEP_SUMMARY:-}" ]]; then
  {
    echo "### Preview for \`$branch\` ($sha)"
    echo "- Web: $web_url"
    echo "- API: $api_url/api"
    echo "- Database: \`$DB_NAME\`"
  } >> "$GITHUB_STEP_SUMMARY"
fi
