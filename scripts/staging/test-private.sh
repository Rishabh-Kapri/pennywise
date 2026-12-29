#!/usr/bin/env bash
# Local regression check. No Fly or Railway credentials, no existing databases.
source "$(dirname "$0")/lib.sh"
source "$REPO_ROOT/scripts/staging/private.sh"
id=$(docker run -d --rm -p 127.0.0.1::5432 -e POSTGRES_HOST_AUTH_METHOD=trust pgvector/pgvector:pg17)
trap 'docker stop "$id" >/dev/null' EXIT
PG_LOCAL_PORT=$(docker port "$id" 5432/tcp | cut -d: -f2)
[[ "$PG_LOCAL_PORT" =~ ^[0-9]+$ ]] || die "missing disposable PostgreSQL port"
_PG_PASSWORD=test
for i in {1..30}; do
  if psql_staging postgres -c 'SELECT 1' >/dev/null 2>&1; then break; fi
  sleep 1
done
# CI copies Railway 18 into Fly 17. The destination already has the agent role.
psql_staging postgres -c 'CREATE ROLE pennywise_agent_ro NOLOGIN'
target_port=$PG_LOCAL_PORT
PG_COPY_IMAGE=pgvector/pgvector:pg18
src=$(docker run -d --rm -p 127.0.0.1::5432 -e POSTGRES_HOST_AUTH_METHOD=trust "$PG_COPY_IMAGE")
trap 'docker stop "$src" "$id" >/dev/null' EXIT
source_port=$(docker port "$src" 5432/tcp | cut -d: -f2)
[[ "$source_port" =~ ^[0-9]+$ ]] || die "missing source port"
PG_LOCAL_PORT=$source_port
for i in {1..30}; do
  if psql_staging postgres -c 'SELECT 1' >/dev/null 2>&1; then break; fi
  sleep 1
done
private_names_for feature/test
DEV_DATABASE_URL="$(local_db_url postgres)"
PREVIEW_SOURCE_EMAIL=source@example.test
migrate_db() (
  cd "$REPO_ROOT/backend/go-pennywise-api"
  DATABASE_URL="$(local_db_url "$1")" GOWORK=off go run -mod=readonly ./cmd/migrations "${2:-up}" "${@:3}"
)
migrate_db postgres up-to 34
psql_staging postgres <<'SQL'
DROP INDEX uniq_tags_budget_name_active;
DROP INDEX idx_monthly_budgets_lookup;
INSERT INTO auth_users (refresh_token_hash) VALUES ('legacy');
INSERT INTO auth_providers (auth_user_id,provider_id,provider_type) SELECT id,'sample','google' FROM auth_users;
INSERT INTO google_provider_users (id,email,name) VALUES ('sample','source@example.test','Sample');
INSERT INTO budgets (name,user_id) SELECT 'Household',id FROM auth_users;
INSERT INTO budget_members (budget_id,user_id,role,is_selected) SELECT id,user_id,'owner',true FROM budgets;
INSERT INTO budgets (name) VALUES ('Unrelated');
SELECT to_regclass('refresh_sessions') IS NOT NULL AS has_sessions \gset
\if :has_sessions
INSERT INTO refresh_sessions (user_id,token_hash,expires_at) SELECT id,'sample',now() FROM auth_users;
\endif
INSERT INTO device_push_tokens (auth_user_id,expo_push_token) SELECT id,'sample' FROM auth_users;
INSERT INTO document_blobs (key,body) VALUES ('unrelated','sample');
SQL
PG_LOCAL_PORT=$target_port
private_clone
[[ "$(psql_staging "$DB_NAME" -c "SELECT max(version_id) FROM goose_db_version WHERE is_applied")" -ge 43 ]]
[[ "$(psql_staging "$DB_NAME" -c "SELECT name FROM budgets")" == Household ]]
[[ "$(psql_staging "$DB_NAME" -c "SELECT email FROM google_provider_users")" == demo@pennywise.local ]]
if [[ "$(psql_staging "$DB_NAME" -c "SELECT to_regclass('refresh_sessions')")" ]]; then
  [[ "$(psql_staging "$DB_NAME" -c "SELECT count(*) FROM refresh_sessions")" == 0 ]]
fi
[[ "$(psql_staging "$DB_NAME" -c "SELECT (SELECT count(*) FROM auth_users WHERE refresh_token_hash IS NOT NULL)
  + (SELECT count(*) FROM device_push_tokens) + (SELECT count(*) FROM document_blobs)
 ")" == 0 ]]
psql_staging "$DB_NAME" -c "UPDATE budgets SET name='Edited'"
# Run in a separate shell so an expected failure cannot disable errexit inside the clone.
set +e
( set -e; PREVIEW_SOURCE_EMAIL=missing@example.test; private_clone )
status=$?
set -e
[[ $status != 0 && "$(psql_staging "$DB_NAME" -c "SELECT name FROM budgets")" == Edited ]]
private_clone
[[ "$(psql_staging "$DB_NAME" -c "SELECT name FROM budgets")" == Household ]]
[[ "$(PG_LOCAL_PORT=$source_port psql_staging postgres -c "SELECT count(*) FROM budgets")" == 2 ]]
# Dev on the newest schema: loan splits and model requests point at rows the copy leaves out.
PG_LOCAL_PORT=$source_port migrate_db postgres up
PG_LOCAL_PORT=$source_port psql_staging postgres <<'SQL'
INSERT INTO accounts (name,budget_id,type) SELECT 'Loan',id,'loan' FROM budgets;
INSERT INTO audit_operations (id,budget_id,operation_type,actor_type,source)
SELECT gen_random_uuid(),id,'SECRET_HISTORY','USER','WEB' FROM budgets, generate_series(1,2);
INSERT INTO loan_splits (budget_id,source_id,operation_id,effective_on)
SELECT a.budget_id,a.id,(SELECT id FROM audit_operations o WHERE o.budget_id=a.budget_id LIMIT 1),'2026-01-01' FROM accounts a;
INSERT INTO loan_metadata (account_id,interest_rate,original_balance,monthly_payment,loan_start_date)
SELECT id,9,1000,100,'2026-01-01' FROM accounts;
INSERT INTO loan_split_parts (revision,account_id,amount,rate) SELECT revision,source_id,100,9 FROM loan_splits;
INSERT INTO llm_usage (budget_id,provider,model,purpose,latency_ms,status) SELECT id,'sample','sample','agent_turn',1,'ok' FROM budgets;
INSERT INTO llm_requests (usage_id,filter,parts) SELECT id,'exact','[{"role":"user","text":"SECRET_PROMPT"}]' FROM llm_usage;
SQL
private_clone
[[ "$(psql_staging "$DB_NAME" -c "SELECT name FROM budgets")" == Household ]]
[[ "$(psql_staging "$DB_NAME" -c "SELECT count(*) FROM loan_split_parts JOIN loan_metadata USING (account_id)")" == 1 ]]
[[ "$(psql_staging "$DB_NAME" -c "SELECT count(*) FROM audit_operations WHERE operation_type='SECRET_HISTORY'")" == 0 ]]
[[ "$(psql_staging "$DB_NAME" -c "SELECT count(*) FROM audit_history")" == 0 ]]
[[ "$(psql_staging "$DB_NAME" -c "SELECT count(*) FROM llm_requests")" == 0 ]]
echo 'Private clone and reset checks passed.'
