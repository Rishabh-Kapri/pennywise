#!/usr/bin/env bash
# Restores a backup into a new, empty local PostgreSQL container.
#   ops/backup/restore.sh <backup.dump>
# It never touches a database that already exists.
set -euo pipefail
[[ $# == 1 && -f "$1" ]] || { sed -n '2,4p' "$0"; exit 1; }
name="pennywise-restore-$(date +%s)"

docker run -d --name "$name" -e POSTGRES_PASSWORD=restore -e POSTGRES_DB=pennywise \
  -p 127.0.0.1::5432 pgvector/pgvector:pg18 >/dev/null
trap 'echo "Restore failed. Removing its container." >&2; docker rm -fv "$name" >/dev/null' ERR
# Over TCP: the image's first start only listens on the socket, then restarts.
for _ in {1..60}; do
  docker exec "$name" pg_isready -q -h 127.0.0.1 -U postgres && break
  sleep 1
done
# The dump grants to these roles, and roles aren't part of a dump.
docker exec "$name" psql -q -h 127.0.0.1 -U postgres -d pennywise \
  -c 'CREATE ROLE pennywise_agent_ro NOLOGIN' -c 'CREATE ROLE pennywise_agent NOLOGIN'
docker exec -i "$name" pg_restore --exit-on-error --no-owner -h 127.0.0.1 -U postgres -d pennywise < "$1"

docker exec "$name" psql -h 127.0.0.1 -U postgres -d pennywise -c "
  SELECT (SELECT max(version_id) FROM goose_db_version) AS migration,
         (SELECT count(*) FROM budgets) AS budgets,
         (SELECT count(*) FROM transactions) AS transactions,
         (SELECT max(created_at) FROM transactions) AS newest_transaction"
echo "Restored: postgres://postgres:restore@$(docker port "$name" 5432 | head -1)/pennywise?sslmode=disable"
echo "Remove it when done: docker rm -fv $name"
