#!/usr/bin/env bash
# Destroy previews (pwp-* apps and pwp_* databases) that no open PR into dev or
# master needs. Without an authenticated `gh` (GH_TOKEN), keeps every branch that
# still exists on origin instead. Lists what it would remove unless --yes.
#
#   scripts/staging/prune.sh [--yes]
source "$(dirname "$0")/lib.sh"

apply=false
[[ "${1:-}" == "--yes" ]] && apply=true

keep_branches() {
  if command -v gh >/dev/null && gh auth status >/dev/null 2>&1; then
    local base
    for base in dev master; do
      gh pr list --repo "$(gh repo view --json nameWithOwner --jq .nameWithOwner)" \
        --base "$base" --state open --limit 200 --json headRefName --jq '.[].headRefName' \
        || die "could not list open PRs"
    done
  else
    git -C "$REPO_ROOT" ls-remote --heads origin | awk '{sub("refs/heads/", "", $2); print $2}'
  fi
}

declare -A keep_apps=() keep_dbs=()
while read -r ref; do
  branch="$ref"
  [[ "$branch" == master || "$branch" == main || "$branch" == dev ]] && continue
  names_for "$branch"
  keep_apps[$APP_API]=1; keep_apps[$APP_CIPHER]=1; keep_apps[$APP_WEB]=1
  keep_dbs[$DB_NAME]=1
done < <(keep_branches)

mapfile -t apps < <(flyctl apps list --org "$FLY_ORG" --json | grep -o '"Name": *"pwp-[^"]*"' | sed -E 's/.*"(pwp-[^"]*)"/\1/' | sort -u)
for app in "${apps[@]}"; do
  [[ -n "${keep_apps[$app]:-}" ]] && continue
  if $apply; then log "destroying $app"; flyctl apps destroy "$app" --yes >/dev/null; else echo "would destroy app $app"; fi
done

start_pg_proxy
mapfile -t dbs < <(psql_staging postgres -c "select datname from pg_database where datname like 'pwp\_%'")
for db in "${dbs[@]}"; do
  [[ -n "${keep_dbs[$db]:-}" ]] && continue
  if $apply; then log "dropping $db"; drop_db "$db"; else echo "would drop database $db"; fi
done
