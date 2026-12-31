# Agent development workflow

Requires Docker with Compose v2+, Go 1.26, Node 22+, npm, and Bash. Run commands from the repository root.

```sh
make setup       # install locked JS dependencies, Chromium, and Go dependencies
make dev         # build/start the isolated demo; prints its web address
make check       # all five Go modules: vet/tests; React: lint/build
make smoke       # fresh database migrations + real API/browser smoke test
make status
make logs
make stop        # stop demo; retain its database
```

On Linux, Chromium may require OS packages: `cd react-frontend && npx playwright install --with-deps chromium`.

## Demo and isolation

`compose.demo.yml` runs PostgreSQL/pgvector, Redis, API, React, and an integration stub. Login using **Try Demo**; the API seeds synthetic accounts, transactions, and a budget. The stack does not read the root `.env` or need Google, Gmail, Temporal, Ollama, or cloud AI credentials. Integration requests return a deterministic 503 with an explanatory message; this environment tests budgeting, not AI output or email ingestion. Use the existing `docker-compose.yml` and service READMEs for real integrations.

React uses a same-origin `/api` proxy, including websockets. Only the web port is published, on loopback. Source edits hot-reload in React; run `make dev` again after backend edits or dependency changes to rebuild. Demo data survives `make stop`.

Each checkout/worktree gets a Compose project name derived from its absolute path, isolating networks and database volumes. For simultaneous worktrees, choose a free port with `DEMO_WEB_PORT=5174 make dev`, or `DEMO_WEB_PORT=0 make dev` for automatic allocation. `COMPOSE_PROJECT_NAME` can override the project name; use the same override for subsequent commands. `./scripts/dev.sh port web 5173` prints the assigned port.

`make smoke` always creates its own project and fresh database, then deletes only that project's resources. It retains service logs in `artifacts/` and browser failure screenshots/traces in `react-frontend/test-results/`. CI uploads these artifacts. To run browser tests against your existing demo: `E2E_BASE_URL=http://127.0.0.1:5173 npm --prefix react-frontend run test:e2e`.

If Docker's bridge DNS cannot download build dependencies on Linux, `DEMO_BUILD_NETWORK=host make dev` uses host networking during builds only. Normal container networking remains isolated.

## Validation and database tests

Validate compares the PR merge tree with its base or a push with its previous commit. Manual runs and unavailable comparisons run everything. Markdown and docs-only changes skip builds. Android changes run the Android checks. Web changes run the web checks and browser suite. Backend changes run Go checks and integration tests, plus browser tests for changes outside ingest. Common build files trigger all jobs.

- `make check-go` runs vet and tests across the four Go modules. `make check-race` runs the same packages under the race detector. GitHub schedules it nightly on the default branch.
- `make -j4 check-web` runs Vitest, lint, type checking and the production build. Browser tests run separately.
- In `android-frontend`, run `npm test` and `npm run typecheck`. Node discovers all `test/*.test.mts` files.
- Validate publishes Go unit coverage as HTML and a Go profile, web coverage as HTML and LCOV, and Android coverage as LCOV for loaded TypeScript modules. Run `npm run test:coverage` in either client for a local report.
- `make check-integration` requires both `PENNYWISE_TEST_DATABASE_URL` and `PENNYWISE_TEST_REDIS_URL`. Use disposable pgvector Postgres 17 and Redis 7 instances. The Postgres role must be able to create databases and roles. CI runs these packages serially because migrations create cluster-wide roles. Never use the shared Fly preview cluster for PR tests.

The demo job builds the Go binaries and demo web bundle once. Two to twelve Playwright shards download that build and use separate disposable stacks with Vite preview via `compose.smoke-ci.yml`. Each shard runs one worker because tests modify the same demo budget. Local `make smoke` uses the development server and builds inside Docker.

Each validation samples active Validate runs once. It divides 12 by the run count, rounds down and uses at least two shards. This is a best-effort allocation. On a metadata lookup failure it uses four. Closing a PR cancels its validation and replaces its Fly deploy with the guarded cleanup. A dev push can reuse a successful same-repository PR smoke result only for an identical Git tree with a current attempt marker (retained seven days). Dispatch Validate manually for a full rerun.

Configure branch protection to require `changes`, `go`, `integration`, `android`, `web` and `smoke`. The smoke check aggregates all shards. Workflow files do not enable branch protection.

Fresh demo databases run every migration normally. Legacy JSON seeds are skipped when their files are absent in the container. Do not use `baseline` to initialize an empty database: that command marks versions 1–6 applied without creating their schema.

## Release coordination

Railway deploys serialize per dev service. Only the newest pending job is retained and checkout happens after acquiring the lock. A previous remote build has up to three minutes to drain. A detached upload is tracked by its own ID for up to ten minutes. A removed or skipped deployment only counts as superseded if a later one succeeded for that service. Check the Railway dashboard before retrying an ambiguous upload or timeout. Raw deployment logs stay private.

Android preview uploads return immediately with a pending build ID. A pending release enables the completion workflow. It disables itself when idle and checks the latest dev release every 15 minutes and on the optional `android-preview-completed` repository dispatch event. No webhook is required. GitHub runs scheduled and repository dispatch triggers from the default branch, so ship the checker to master as well as dev. Until then, after EAS finishes, manually run the Android preview release on dev with the build ID. A failed build needs an explicit new release. Only the API redeploy queues behind other API deploys. The Android workflow owns `ANDROID_APK`.

## Task and review contract

Use `.github/ISSUE_TEMPLATE/development-task.md` to define observable acceptance criteria, affected services, edge cases, and verification before implementation. Keep changes scoped; preserve unrelated working-tree edits. For API changes, update all affected clients and add request/response coverage. For cross-service changes, test the producing and consuming sides. Budget IDs and verified internal auth must remain enforced.

Before handing work back, report what changed, checks actually run, and any remaining limitations. Use screenshots/traces for UI failures and correlation IDs for backend debugging. Never claim a skipped check passed.

## API contracts

`contracts/core.schema.json` defines the core login, budgets, accounts, and transaction-create response shapes. Playwright validates actual responses with Ajv during `make smoke`. Additive fields are allowed; missing fields and incompatible types fail. Extend this initial contract and its exercised endpoints as features grow; it is not a complete API specification. Update relevant React and Android types together when changing a contract.

Reference: [Playwright test configuration](https://playwright.dev/docs/test-configuration) and [Ajv validation](https://ajv.js.org/guide/getting-started).
