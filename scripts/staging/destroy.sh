#!/usr/bin/env bash
# Tear down one branch's preview: its three Fly apps and its database.
#
#   scripts/staging/destroy.sh BRANCH
#
# The dev staging env (branch "dev") is kept unless FORCE=1.
source "$(dirname "$0")/lib.sh"

branch="${1:-}"
names_for "$branch"
if [[ "$branch" == dev && "${FORCE:-}" != 1 ]]; then
  die "refusing to destroy the dev staging env without FORCE=1"
fi

apps=("$APP_WEB" "$APP_CIPHER" "$APP_API")
dbs=("$DB_NAME")
if [[ "${PRIVATE_ONLY:-}" == 1 ]]; then
  apps=()
  dbs=()
fi
if [[ "$branch" != dev ]]; then
  private_names_for "$branch"
  apps+=("$APP_WEB" "$APP_API")
  dbs+=("$DB_NAME" "${DB_NAME}_load" "${DB_NAME}_old")
fi
for app in "${apps[@]}"; do
  if app_exists "$app"; then
    log "destroying $app"
    flyctl apps destroy "$app" --yes >/dev/null
  fi
done

start_pg_proxy
for db in "${dbs[@]}"; do drop_db "$db"; done
echo "Preview for $branch removed."
