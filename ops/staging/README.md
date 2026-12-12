# Fly staging and branch previews

Throwaway environment. Anything can break here; new features land here first.

| Branch | Web | Database |
|---|---|---|
| `dev` | https://pennywise-web-staging.fly.dev | `pennywise_staging` |
| a branch with an open PR into `dev` or `master` | `https://pwp-<slug>-<hash>-web.fly.dev` | `pwp_<slug>_<hash>` |

Each env is three Fly apps (`-web`, `-api`, `-cipher`) in `sin`. Log in with **Try demo**; Google login is off here.

## How it fits

- **Postgres:** one app, `pennywise-staging-postgres` (pgvector 17, `postgres.fly.toml`). `pennywise_template` holds a copy of the Railway dev DB. Every env's database is a clone of it, so a branch's migrations only touch its own copy. Nothing may connect to the template, or cloning fails.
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

## Scripts (`scripts/staging/`)

```bash
scripts/staging/deploy.sh [branch]          # default: current branch. RESET_DB=1, NEW_SECRETS=1, ONLY=api,web
scripts/staging/destroy.sh <branch>
scripts/staging/prune.sh [--yes]            # previews with no open PR (or, without gh, no branch)
DEV_DATABASE_URL=... scripts/staging/refresh-base-db.sh [--reset-dev]   # re-copy dev into the template
```

They need `flyctl`, `go`, `psql`, `rsync`, `curl`, `openssl`. The Postgres password is read from its machine over `fly ssh`, so a Fly token is the only credential.
