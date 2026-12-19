# Fly staging and branch previews

Throwaway environment. Anything can break here; new features land here first.

| Branch | Web | Database |
|---|---|---|
| `dev` | https://pennywise-web-staging.fly.dev | `pennywise_staging` |
| Owner-authored feature PR | `https://pwpriv-<slug>-<hash>-web.fly.dev` | `pwpriv_<slug>_<hash>` |
| Other same-repository feature PR | `https://pwp-<slug>-<hash>-web.fly.dev` | `pwp_<slug>_<hash>` |

Each standard env is three Fly apps (`-web`, `-api`, `-cipher`) in `sin`. Log in with **Try demo**; Google login is off here.

## Private personal demo

Owner-authored, same-repository feature PRs into `dev` or `master` automatically request the private preview on open, reopen and update. The workflow checks out the merge commit with the base. Forks are skipped. Other authors get the standard demo.

For a manual run, use **Fly staging previews → Run workflow** on a trusted feature branch containing this workflow. Select **private_preview**. Leave **reset_db** off to keep edits between deployments. The first run takes a fresh Railway dev snapshot. Select **reset_db** to replace that private copy with a fresh one. Ordinary PR deployments and the shared staging template are independent.

Before the first run, configure a protected GitHub environment named `private-preview` with required reviewers and these environment secrets. Keep the source URL out of repository-wide secrets. Review the **checked-out branch** before approving because the workflow runs its scripts.

- `DEV_DATABASE_URL` — public PostgreSQL URL for Railway dev, preferably read-only with access to the full dump.
- `PREVIEW_SOURCE_EMAIL` — exact Google email of the dev account to use. The clone must match one active user with at least one active budget.
- `PREVIEW_PASSWORD` — a strong, unique single-line password. Spaces and punctuation are supported. Use at least 24 random characters. Generate one with `openssl rand -hex 24`.

The existing Fly token must be available to this job. Open the **Web** URL in the run summary, choose **Try Demo** and enter username `preview` and the preview password in the browser prompt. The landing page is public. The API challenges the demo login directly and issues regular Pennywise tokens after authentication. Each deployment rotates the signing key. Close the browser session to clear cached HTTP credentials on shared devices.

The private apps use the `pwpriv-` prefix and run only web and API. No Google sign-in, Cipher, mail sync, scheduled transaction creation or job processing. Demo restrictions still apply. The copy retains the chosen user's ID, accessible budgets (including shared budgets), roles, selection and related financial data. All Google identities are replaced with one demo identity. API keys, sessions, AI provider credentials, statement passwords, mail connections, push tokens and queued work are excluded. Other members' names may be missing.

**Trust boundary.** The temporary dump and unpublished restore contain other users' data before filtering. This uses the existing Fly staging Postgres cluster and its administrative login. Only use it where all staging operators and deployed code are trusted. A filtered copy still contains sensitive financial records, documents and transaction text.

For local deployment export those three variables, authenticate Fly and use PostgreSQL 18 clients. Run `PRIVATE_PREVIEW=1 scripts/staging/deploy.sh feature/roadmap`. Add `RESET_DB=1` only to discard private preview edits. A failed restore, filter or migration leaves the previous database in place. The swap happens before app deployment.

Closing the last PR removes both previews once this cleanup code is on its base branch. For a standalone manual preview, run `PRIVATE_ONLY=1 scripts/staging/destroy.sh feature/roadmap` when finished. Weekly pruning covers ordinary previews only.

## Recovery after deleting the Fly database app

1. Check the Fly organization, surviving volumes and snapshots before provisioning. Verify Redis separately with `flyctl redis list --org personal`.
2. For a fresh database use the app name, Singapore region and pgvector image from `postgres.fly.toml`, a new random `POSTGRES_PASSWORD` Fly secret and an encrypted 3 GB `pg_data` volume. Keep Postgres private. Update or remove any stale `STAGING_PG_PASSWORD` override.
3. Create an empty `pennywise_template` database. Run the API migrations on `pennywise_staging` first so the cluster has the `pennywise_agent_ro` role referenced by private restores.
4. Redeploy dev and reopen or update each PR. Standard demos seed synthetic data. Private previews rebuild from dev. Preview-only edits require an existing backup.

## How it fits

- **Postgres:** one app, `pennywise-staging-postgres` (pgvector 17, `postgres.fly.toml`). `pennywise_template` starts empty after recovery. Standard previews clone it, migrate and seed synthetic demo data. Private previews restore separately from Railway dev. Nothing may connect to the template, or cloning fails.
- **Redis:** the shared Upstash `pennywise-api-cache`.
- **Web:** built with `VITE_API_URL=/api`. Its nginx (`nginx.conf` here, swapped in at deploy) proxies `/api` and `/ws` to the env's API, so the browser stays on one origin and the API's CORS list needs no preview URLs.
- **Secrets:** generated per env on first deploy (`JWT_SECRET`, shared `INTERNAL_AUTH_TOKEN`, `LLM_CREDENTIALS_KEY`). Dev's AI keys don't open here: they were sealed with dev's `LLM_CREDENTIALS_KEY`.
- **Demo user:** seeded by the API on the first `POST /api/auth/demo`, which the deploy makes.
- Ingest, Gmail and the Temporal services aren't deployed.

## CI

`.github/workflows/staging.yml` (needs the `FLY_API_TOKEN` repo secret, an org token from `fly tokens create org personal`):
- PR into `dev` or `master` opened, reopened or pushed to → `deploy.sh <head branch>`. PRs whose head is `dev` or `master`, and PRs from forks, get none.
- PR merged or closed → `destroy.sh <head branch>`, unless another open PR still uses that branch.
- push to `dev` → redeploys the `dev` staging env (docs/Android-only pushes skipped)
- weekly → `prune.sh --yes` drops previews no open PR needs
- manual run → any branch, optionally re-cloning its database

The PR's branch must contain this workflow (branch off a `dev` that has it). Railway deploys (`workflow.yml`) are separate and unchanged.

For an app lookup failure, check the repository Actions variables `STAGING_PG_APP` (default `pennywise-staging-postgres`) and `FLY_ORG` (default `personal`). The token must see the database app and be able to create previews in its organization. The workflow lists visible staging candidates on failure. It never guesses a destination for personal data.

If Fly SSH cannot read the staging database password, set the optional Actions secret `STAGING_PG_PASSWORD` to the PostgreSQL password from `pennywise-staging-postgres`. Deployments use it before trying SSH. The Fly token is still required for the tunnel and deployment.

## Scripts (`scripts/staging/`)

```bash
scripts/staging/deploy.sh [branch]          # default: current branch. RESET_DB=1, NEW_SECRETS=1, ONLY=api,web
scripts/staging/destroy.sh <branch>
scripts/staging/prune.sh [--yes]            # previews with no open PR (or, without gh, no branch)
DEV_DATABASE_URL=... scripts/staging/refresh-base-db.sh [--reset-dev]   # re-copy dev into the template
```

They need `flyctl`, `go`, `psql`, `rsync`, `curl`, `openssl`. The Postgres password is read from its machine over `fly ssh`, so a Fly token is the only credential.
