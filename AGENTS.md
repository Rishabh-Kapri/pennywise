# Pennywise

Personal budgeting app (YNAB-style) with AI transaction classification from bank emails.
**Before working in a directory, read its `AGENTS.md`.**

| Path | What | Guide |
|---|---|---|
| `backend/go-pennywise-api` | Core REST API (Gin, pgx) | [AGENTS.md](backend/go-pennywise-api/AGENTS.md) |
| `backend/cipher` | Email classification pipeline + chat agent | [AGENTS.md](backend/cipher/AGENTS.md) |
| `backend/ingest` | Message ingestion (email, SMS, API) → job queue | [AGENTS.md](backend/ingest/AGENTS.md) |
| `backend/shared` | Shared Go module (repos, models, middleware, transport) | [AGENTS.md](backend/shared/AGENTS.md) |
| `react-frontend` | Main web app (React 19, Redux Toolkit) | [AGENTS.md](react-frontend/AGENTS.md) |
| `android-frontend` | Expo React Native app | [AGENTS.md](android-frontend/AGENTS.md) |

`docs/` holds architecture notes. Code from before the job queue (go-gmail, Temporal workflows, file-parser, the Redis queue) is on the `archive/old-code-2026-12-24` branch.

## Main flow

Gmail push → `ingest` → Postgres job queue → `cipher` classification → go-pennywise-api creates the transaction (deduped on `(budget_id, dedupe_hash)`) → websocket → clients.

## Cross-cutting rules

- **Changed `backend/shared`? Re-vendor every Go service.** Docker and CI build with `-mod=vendor`. See [backend/shared/AGENTS.md](backend/shared/AGENTS.md).
- **Migration numbers must be sequential and unique.** goose panics on a duplicate. Renumber yours to the end after rebasing (`backend/shared/migrations/sql`, guide in its `README.md`). A change to an existing table is a new file with an `ALTER`; never edit an applied one.
- Every API call is budget-scoped by the `X-Budget-ID` header, and the user must be in `budget_members` (roles owner/editor/viewer; viewers may only read). `budgets.user_id` is the owner, whose AI keys run the budget. Service-to-service calls send the caller's own `INTERNAL_AUTH_TOKEN`; receivers accept the tokens listed in `SERVICE_TOKENS`.

## Run

```bash
docker-compose up --build   # postgres, redis, api, cipher, ingest
```

Deploy: CI (`.github/workflows/workflow.yml`) ships the backend to Railway on push to `dev`. Self-hosted via Docker Compose.

Fly runs private previews for owner-authored same-repository feature PRs into dev or master. Closing the last PR removes its preview. See [ops/staging/README.md](ops/staging/README.md).

**Agents: clean up what you start.** Before you report back, stop every dev server, `go run`, watcher and container you started to test something, and remove the containers. Don't leave them running for the user to look at; they start their own. Never stop a process or container you didn't start: other sessions and the user's own servers run alongside yours.

## Bugs and fixes need evidence

- **Reproduce a reported bug on current `dev` before fixing it.** If it isn't valid, say so on the issue, with proof, instead of changing code.
- **Every fix shows proof, before and after:** screenshots for anything visible, otherwise API responses, terminal or test output. Put it in both the PR and the issue, not only in chat. Use real output, and say plainly what you couldn't check.
- **Made-up data only.** This repository is public. Screenshots go in the private `pennywise-issues` repo under `shots/`.
- One branch and one PR into `dev` per bug, with a regression test that fails without the fix.

## Working with pennywise-issues

Bugs are tracked in the private `Rishabh-Kapri/pennywise-issues` repo. Its README covers labels, milestones and test setup.

- **Label a bug `in progress` as soon as you pick it,** before you start: `gh issue edit <n> -R Rishabh-Kapri/pennywise-issues --add-label "in progress"`. Skip bugs that already have it, since another session may be on them.
- Keep the label while the fix waits in an open PR. Remove it if you drop the bug or it isn't valid.
- Put `Fixes Rishabh-Kapri/pennywise-issues#<n>` in the PR. Don't close the issue by hand before the fix is merged.
- File a new bug you find along the way as its own issue, with proof. Don't fix it in the same PR.

## Maintenance

When a change makes an `AGENTS.md` wrong, fix it in the same change. Keep these files lean: rules and gotchas only, no feature narratives.
