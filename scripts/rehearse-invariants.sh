#!/usr/bin/env bash
# Runs only against a disposable PostgreSQL cluster. Supply a trusted dev
# custom-format dump, never a connection string. No application workers run.
set -euo pipefail
umask 077
export LC_ALL=C
dump=${1:?usage: scripts/rehearse-invariants.sh /absolute/path/to/dev.dump}
[[ -s "$dump" ]] || exit 1
ref=cfbed29b0b6892fab001988572d364915707565b
base=b39669473df04f1f5bd63b31a4160157ce87f448
tmp=$(mktemp -d)
cid=
cleanup() {
  if [[ -n "$cid" ]]; then docker rm -fv "$cid" >/dev/null; fi
  rm -rf "$tmp"
}
trap cleanup EXIT
trap 'exit 130' INT TERM
# Model a two-parent merge into dev and its inverse without moving a ref.
git merge-base --is-ancestor "$base" "$ref"
git_tmp=$(mktemp -d "$tmp/git.XXXXXX")
git init -q "$git_tmp"
git -C "$git_tmp" fetch -q --depth=2 --no-tags "$(git rev-parse --show-toplevel)" "$base" "$ref"
(
  cd "$git_tmp"
  git config user.name "Rollback rehearsal"
  git config user.email "rehearsal@example.invalid"
  git checkout --quiet --detach "$base"
  git merge --quiet --no-ff -m "Simulate PR merge" "$ref"
  git revert --no-commit -m 1 HEAD
  [[ $(git write-tree) == "$(git rev-parse "$base^{tree}")" ]]
  echo "Revert reproduced the pre-merge dev tree."
)
git archive "$ref" backend | tar -x -C "$tmp"
(cd "$tmp/backend/go-pennywise-api" && GOOS=linux CGO_ENABLED=0 go build -o "$tmp/migrations" ./cmd/migrations)
mkdir "$tmp/base"
git archive "$base" backend | tar -x -C "$tmp/base"
(cd "$tmp/base/backend/go-pennywise-api" && GOOS=linux CGO_ENABLED=0 go build -o "$tmp/legacy" ./cmd/migrations)
cid=$(docker run -d --rm --network none -e POSTGRES_HOST_AUTH_METHOD=trust pgvector/pgvector:pg18)
for _ in {1..60}; do
  docker exec "$cid" pg_isready -h 127.0.0.1 -U postgres >/dev/null && break
  sleep 1
done
docker cp "$tmp/migrations" "$cid":/tmp/migrations
docker cp "$tmp/legacy" "$cid":/tmp/legacy
legacy() {
  docker exec -e 'DATABASE_URL=postgres://postgres@127.0.0.1/drill?sslmode=disable' "$cid" /tmp/legacy up
  version 34
}
sql() { docker exec -i "$cid" psql -XqAt -U postgres -d drill -v ON_ERROR_STOP=1 "$@"; }
migrate() {
  docker exec -e 'DATABASE_URL=postgres://postgres@127.0.0.1/drill?sslmode=disable' "$cid" /tmp/migrations "$@"
}
restore() {
  docker exec "$cid" createdb -U postgres drill
  docker exec -i "$cid" pg_restore --exit-on-error --no-owner -U postgres -d drill <"$dump"
}
version() {
  [[ $(sql -c 'SELECT max(version_id) FROM goose_db_version WHERE is_applied') == "$1" ]] ||
    { echo "Expected schema $1" >&2; exit 1; }
  echo "Schema $1 verified"
}
# Keep hashes in private temporary files. Output only names of changed tables.
fingerprint() {
  sql <<'SQL'
SELECT format('SELECT %L, count(*), md5(string_agg(h, '''' ORDER BY h)) FROM (SELECT md5(to_jsonb(t)::text) h FROM public.%I t) rows',tablename,tablename)
FROM pg_tables WHERE schemaname='public' ORDER BY tablename
\gexec
SQL
}
ledger() {
  sql <<'SQL'
SELECT md5(string_agg((to_jsonb(t)-'updated_at'-'version'-'tag_ids')::text,'' ORDER BY id)) FROM transactions t;
SELECT md5(string_agg((to_jsonb(m)-'carryover_balance')::text,'' ORDER BY id)) FROM monthly_budgets m;
SQL
}
docker exec "$cid" psql -U postgres -qc 'CREATE ROLE pennywise_agent_ro NOLOGIN'
restore
version 34
fingerprint >"$tmp/before"
ledger >"$tmp/ledger"
sql -c "SELECT md5(string_agg((to_jsonb(u)-'refresh_token_hash')::text,'' ORDER BY id)) FROM auth_users u" >"$tmp/users"
sql -c 'CREATE TABLE drill_balances AS SELECT id,carryover_balance FROM monthly_budgets'
migrate up
version 42
ledger | cmp - "$tmp/ledger"
sql -c 'SELECT count(*) FROM category_balances_by_month' >/dev/null
migrate down-to 34
version 34
ledger | cmp - "$tmp/ledger"
sql -c 'SELECT count(available_balance) FROM category_balances_by_month' >/dev/null
legacy
sql -c "SELECT md5(string_agg((to_jsonb(u)-'refresh_token_hash')::text,'' ORDER BY id)) FROM auth_users u" | cmp - "$tmp/users"
echo "Changed stored carryovers after downgrade:"
sql -c 'SELECT count(*) FROM monthly_budgets m JOIN drill_balances d USING(id) WHERE m.carryover_balance IS DISTINCT FROM d.carryover_balance'
sql -c 'DROP TABLE drill_balances'
fingerprint >"$tmp/after"
echo "Tables with changed rows after downgrade:"
comm -23 "$tmp/before" "$tmp/after" | cut -d'|' -f1
migrate up
version 42
# Write only in this isolated copy. Choose an existing funded category and
# inject an expense and a larger assignment in its month.
sql <<'SQL'
CREATE TABLE drill_write AS
SELECT m.id, m.budget_id, m.category_id, m.month, m.budgeted, a.id account_id, gen_random_uuid() txn_id
FROM monthly_budgets m JOIN categories c ON c.budget_id=m.budget_id AND c.id=m.category_id
JOIN accounts a ON a.budget_id=m.budget_id
WHERE NOT c.deleted AND NOT c.is_system AND NOT a.deleted AND a.type IN ('checking','savings')
AND m.month ~ '^[0-9]{4}-(0[1-9]|1[0-2])$' AND m.budgeted>0 LIMIT 1;
UPDATE monthly_budgets m SET budgeted=m.budgeted+123.45 FROM drill_write d WHERE m.id=d.id;
INSERT INTO transactions(id,budget_id,account_id,category_id,date,amount,status)
SELECT txn_id,budget_id,account_id,category_id,month||'-01',-23.45,'MANUAL' FROM drill_write;
SQL
ledger >"$tmp/changed"
migrate down-to 34
legacy
ledger | cmp - "$tmp/changed"
[[ $(sql -c 'SELECT count(*) FROM drill_write d JOIN monthly_budgets m ON m.id=d.id
 JOIN transactions t ON t.id=d.txn_id WHERE m.budgeted=d.budgeted+123.45 AND t.amount=-23.45') == 1 ]]
echo "Post-upgrade transaction and assignment survived downgrade."
docker exec "$cid" dropdb -U postgres drill
restore
legacy
fingerprint | cmp - "$tmp/before"
echo "Fresh restore matched all original public table rows."
