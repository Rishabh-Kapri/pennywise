#!/usr/bin/env bash
# Saves one copy of the Pennywise database a day on this computer. See README.md.
# Cron runs it every hour: it stops at once if today's copy is there, so a day
# the computer was off at one hour is caught up at the next.
set -euo pipefail
umask 077

config="${PENNYWISE_BACKUP_CONFIG:-$HOME/.config/pennywise/backup.env}"
[[ ! -f "$config" ]] || . "$config"
dir="${BACKUP_DIR:-$HOME/backups/pennywise}"
# Must be at least as new as the server, which runs PostgreSQL 18.
image="${BACKUP_IMAGE:-pgvector/pgvector:pg18}"

mkdir -p "$dir"
exec 9> "$dir/.lock"
flock -n 9 || exit 0

name="pennywise-$(date +%F).dump"
[[ ! -f "$dir/$name" ]] || exit 0
part="$dir/.$name.part"

# A failure is tried again in an hour, so speak up only once copies are getting old.
failed() {
  rm -f "$part"
  echo "$(date '+%F %T') backup failed" >&2
  [[ -z "$(find "$dir" -name 'pennywise-*.dump' -mmin -2160 -print -quit)" ]] || return 0
  DBUS_SESSION_BUS_ADDRESS="${DBUS_SESSION_BUS_ADDRESS:-unix:path=/run/user/$(id -u)/bus}" \
    notify-send -u critical 'Pennywise backup' "No new backup for over a day. See $dir/backup.log" 2>/dev/null || true
}
trap 'code=$?; [[ $code == 0 ]] || failed' EXIT

export DATABASE_URL="${DATABASE_URL:?set it in $config}"
timeout 30m docker run --rm --network host -e DATABASE_URL "$image" \
  sh -c 'exec pg_dump --dbname="$DATABASE_URL" --format=custom --lock-wait-timeout=60s' > "$part"
# Reads the whole copy back. A cut-off or empty one must not count.
docker run --rm -i --network none "$image" pg_restore -f - < "$part" |
  awk '/^COPY public\.transactions /{on=1; next} /^\\\.$/{on=0} on{n++} END{exit !n}' ||
  { echo "The copy can't be read or has no transactions" >&2; exit 1; }
mv "$part" "$dir/$name"

# Old copies go only once a new one is safe. Kept: the newest 14, then the
# newest of each of 8 weeks and 12 months.
declare -A weeks=() months=()
count=0
while read -r file; do
  day="${file#pennywise-}" day="${day%.dump}"
  week="$(date -d "$day" +%G-%V)" month="${day%-*}" keep=
  count=$((count + 1))
  (( count > 14 )) || keep=1
  if [[ -z "${weeks[$week]:-}" ]] && (( ${#weeks[@]} < 8 )); then weeks[$week]=1 keep=1; fi
  if [[ -z "${months[$month]:-}" ]] && (( ${#months[@]} < 12 )); then months[$month]=1 keep=1; fi
  [[ -n "$keep" ]] || rm -- "$dir/$file"
done < <(find "$dir" -maxdepth 1 -name 'pennywise-????-??-??.dump' -printf '%f\n' | sort -r)

echo "$(date '+%F %T') saved $name ($(du -h "$dir/$name" | cut -f1))"
