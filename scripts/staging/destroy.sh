#!/usr/bin/env bash
source "$(dirname "$0")/lib.sh"

branch="${1:-}"
private_names_for "$branch"
apps=("$APP_WEB" "$APP_API")
dbs=("$DB_NAME" "${DB_NAME}_load" "${DB_NAME}_old")
for app in "${apps[@]}"; do
  if app_exists "$app"; then
    log "destroying $app"
    flyctl apps destroy "$app" --yes >/dev/null
  fi
done

start_pg_proxy
for db in "${dbs[@]}"; do drop_db "$db"; done
echo "Preview for $branch removed."
