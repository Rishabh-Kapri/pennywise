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

for app in "$APP_WEB" "$APP_CIPHER" "$APP_API"; do
  if app_exists "$app"; then
    log "destroying $app"
    flyctl apps destroy "$app" --yes >/dev/null
  fi
done

start_pg_proxy
log "dropping database $DB_NAME"
drop_db "$DB_NAME"
echo "Preview for $branch removed."
