#!/usr/bin/env bash
# Sets up the daily backup on this computer. Run it again after changing
# backup.sh or the database password. Needs `railway login`, jq and Docker.
#   ops/backup/install.sh <Railway project ID> [environment] [Postgres service]
set -euo pipefail
umask 077
[[ $# -ge 1 ]] || { sed -n '2,4p' "$0"; exit 1; }

config="$HOME/.config/pennywise/backup.env"
script="$HOME/.local/bin/pennywise-backup"
dir="$HOME/backups/pennywise"
mkdir -p "$(dirname "$config")" "$(dirname "$script")" "$dir"

# The address goes straight into the file and is never printed.
address="$(railway variables --project "$1" --environment "${2:-dev}" --service "${3:-Postgres}" --json |
  jq -er 'select(.RAILWAY_TCP_PROXY_DOMAIN and .PGPASSWORD) |
    "postgresql://\(.PGUSER|@uri):\(.PGPASSWORD|@uri)@\(.RAILWAY_TCP_PROXY_DOMAIN):\(.RAILWAY_TCP_PROXY_PORT)/\(.PGDATABASE|@uri)"')" ||
  { echo "Railway gave no public address for that database" >&2; exit 1; }
{ [[ ! -f "$config" ]] || grep -v '^DATABASE_URL=' "$config" || true; printf 'DATABASE_URL=%q\n' "$address"; } > "$config.new"
mv "$config.new" "$config"

install -m 700 "$(dirname "$0")/backup.sh" "$script"
line="17 * * * * $script >> $dir/backup.log 2>&1 # pennywise-backup"
{ crontab -l 2>/dev/null | grep -v '# pennywise-backup$' || true; echo "$line"; } | crontab -

"$script"
echo "Backups go to $dir, one a day."
