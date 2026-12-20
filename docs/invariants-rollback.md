# Rolling back the invariants release on Railway dev

**Keep writes paused until the release passes its checks.** An immediate fallback can then use the pre-merge backup without losing new work. Reverting Git alone leaves the old API looking for the column removed by migration 40.

## What was tested on 20 December 2026

The rehearsal used dev `b3966947` (schema 34) and `fix/invariants_dev` `cfbed29b` (schema 42). The local tag `pre-invariants` points to the former. The script uses those exact commits, excluding roadmap migrations 43 and later.

- A simulated merge commit followed by `git revert -m 1` reproduced the original dev tree.
- A read-only dump of Railway dev restored into isolated PostgreSQL 18 with pgvector. The candidate migration program upgraded 34 → 42, downgraded to 34 and upgraded again. The old migration program accepted the downgraded database.
- A downgrade with no intervening writes changed **69 stored carryovers**. Migration 40 recomputes them using the old rule. Only monthly budgets and auth users differed across public tables. Auth differences were confined to cleared refresh token hashes.
- A second downgrade retained an injected expense and an assignment increase. This test does not cover every type of new write. The legacy API needs stored monthly rows, including for activity in previously unassigned months.
- A fresh restore matched every original public table's row fingerprint. This comparison excludes roles, grants, sequences and external state. Railway traffic switching, sign-in and application behavior still require release checks.

## Before merging

1. Confirm `git fetch origin` still gives those two heads and the database reports 34. If either changed, update the pinned commits and repeat the rehearsal. Use a merge commit with dev as the first parent.
2. Block traffic and quiesce the API, scheduled tasks, ingestion, Cipher workers and any other writers. Drain in-flight work. Record service versions, database settings and role grants. Coordinate automatic deploys so no old instance writes against schema 42.
3. Take a **fresh** snapshot and a PostgreSQL 18 custom dump with grants. Use a private directory outside the repo on encrypted storage. With libpq variables explicitly set for Railway dev, run the following in a shell without tracing.

```bash
umask 077
backup_dir=$(mktemp -d "${BACKUP_ROOT:?set a private backup directory}/invariants.XXXXXXXX")
PGOPTIONS='-c default_transaction_read_only=on' pg_dump -Fc --lock-wait-timeout=10s -f "$backup_dir/dev34.dump" &&
  scripts/rehearse-invariants.sh "$backup_dir/dev34.dump"
```

4. Only proceed on success. The rehearsal requires Git history for both commits, Go, Docker and a trusted dump containing an active funded category. It runs migrations exclusively in a new container with networking disabled. Keep the backup until the rollback window closes. Have the candidate migration binary available independently of the deployment.
5. After deployment, check schema 42, API health, account totals, category assignments, Ready to Assign and the latest reconciliation. Confirm sign-in with a test account. Account for any writes from smoke tests or startup jobs before choosing a rollback path.

## If the release fails

Keep writers stopped. Pause redeploys, record the actual schema version and back up the failed state before any recovery. Goose can commit earlier migrations before a later migration fails.

**No new work to preserve.** Restore the frozen backup into a fresh empty PostgreSQL 18 database with pgvector available and the original roles provisioned, including `pennywise_agent_ro`. Use the application owner for the restore. Keep the failed database intact.

```bash
pg_restore --exit-on-error --no-owner --dbname="${EMPTY_RECOVERY_DB:?set a fresh database name}" "$backup_dir/dev34.dump"
```

Verify schema 34, role grants, sequences and ledger totals. Switch all dev services to the recovered database. Check GitHub deployment secrets too, since the workflow can overwrite Railway variables. Revoke restored refresh tokens before reopening access if sessions changed after the snapshot.

**New work to preserve.** Prefer a forward fix. Restoring the older dump alone discards later writes. For a downgrade, rehearse on a copy of the failed state first. Inspect non-owner working memory, refresh sessions, tag merges, recurring anchor days, statement versions and missing monthly rows. Export any data that needs preserving. Review the privilege changes in migration 35 before re-enabling agent SQL. Only after validating the result, run the candidate's `./migrations down-to 34` with DATABASE_URL scoped to the intended dev database. Never use this recipe with later roadmap migrations installed. Verify the carryovers and reconcile recent activity before resuming writes.

## Restore code and reopen

For a two-parent merge only, prepare a revert from current dev. Check the first parent against the recorded dev commit. If later changes depend on the release, resolve those dependencies before deploying.

```bash
git switch -c revert/invariants origin/dev
git show -s --format='%H %P' "${MERGE_SHA:?set the actual merge commit}"
git revert -m 1 "$MERGE_SHA"
git diff --stat pre-invariants HEAD
```

Deploy the reviewed revert against schema 34. Confirm old migration startup succeeds, test sign-in, check the budget and account screens, compare balances and verify one reversible test write. Resume workers and traffic only after these checks pass. Retain the failed snapshot for investigation.
