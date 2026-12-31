# AGENTS.md — backend/shared

Shared Go module (`github.com/Rishabh-Kapri/pennywise/backend/shared`): repository ports and their Postgres adapter, models, HTTP transport, middleware, logging, utils. Imported by cipher, go-pennywise-api, ingest.

## Test

```bash
cd backend/shared && go test ./...   # or: make check (fmt + vet + test)
```

Postgres integration tests (`adapters/postgres/*_integration_test.go`) skip unless `PENNYWISE_TEST_DATABASE_URL` names a role that can `CREATE DATABASE`; each run creates a throwaway database, applies `migrations/sql`, and drops it. Use the `pgvector/pgvector:pg17` image (see `integration_test.go`).


## Layout

- `ports/repository/` — repository ports: one interface per aggregate. A large one is composed of small ones by responsibility (`TransactionReader`, `TransactionWriter`, `TransactionDeduper`): depend on the small one you need, and add a method to the part it belongs to. Also here: `DBTxn`, `BulkInserter`, `ErrNotFound`. No driver types. `MailConnectionRepository` (table `mail_connections`) holds ingest's connected mailboxes: `budget_ids` is an array without a foreign key, so readers must skip budgets that no longer exist
- `adapters/postgres/` — the Postgres adapter for those ports (pgx + squirrel). A struct per responsibility, holding only what it uses; a constructor for a composed port embeds them (`NewTransactionRepository`, `NewAudit`, `NewLoanLinks`)
- `ports/job/` — job port (`Broker`, `JobStore`) with the Postgres adapter in `adapters/postgres/job*.go` (broker, reader, control, log) and an in-memory one in `adapters/memory/`. `factory.ConnectJob` wraps the broker in `job.ObservedBroker`, which records each state change as a `job_events` row through the store's `JobLog` (Postgres, at `JOB_STORE_URL`). Every job is on a named queue. There is no routing: `Enqueue` needs `job.WithQueue` and refuses a job without one; to send a type to several queues, enqueue once per queue (dedupe is per `(queue, type, idempotency_key)`). `ClaimJob` takes a list of queues. Queue names and job types are constants in `model/jobs.go`; the message pipeline's payloads are in `model/messagePipeline.go`, statement ones in `model/statementImport.go`. Handlers use the helpers in `jobrunner/handler.go`. `JobStore.ListTrees` and `Overview` take a `JobScope`; anything serving a user must use them: there is no unscoped list. Broker adapters write no history. Jobs carry `job.Metadata` (correlation ID, origin service), captured at enqueue by `job.MetadataFromContext`; restore it with `Metadata.Context` before running a job. Never put the user, budget or internal-verified flag in it: a stored value must not grant trust. With `JOB_DRIVER=memory` the history is printed to the console (`memory.NewMemoryJobLogAdapter`) and there is no `JobStore`
- `jobrunner/` — workers don't poll. The trigger `jobs_notify_queued` notifies `jobs_queued` when a job is queued, `job.Watcher` listens, and idle workers sleep until then or until the next delayed job is due (`idle.go`). They look every 10 s only while that connection is down, and every 5 minutes in case a wake-up was lost. `LISTEN` needs a direct connection: a transaction pooler such as PgBouncer swallows it
- `adapters/redis/` — job updates and a chat's Stop over Redis pub/sub. Its tests skip unless `PENNYWISE_TEST_REDIS_URL` names a throwaway Redis
- `factory/` — `ConnectDB(Config)`: picks the adapter from `DATABASE_DRIVER` (default `postgres`) and returns the ports. The only package outside `adapters/` that imports an adapter
- `migrations/sql/` — embedded goose migrations for Postgres; how to write one: `migrations/sql/README.md`. Run by `go-pennywise-api/cmd/migrations`. Other databases get a sibling (`migrations/mongodb/`)
- `model/` — domain structs and enums
- Ask `UserLLMModel.PrivacyRule(task)`, never `Privacy.Rule`, whether a model may do something: receipts are off by default for a model that isn't local.
- `photo/` — turns a photo by its EXIF note. Used by cipher before reading and by the API when it joins pages. Check `photo.TooLarge` before decoding an upload and use `photo.PixelBudget` to bound the total for multiple pages.
- `pipeline/` — the system pipelines (messages, statements and receipts; PDFs and background agents later): one file per pipeline in `pipelines/<id>.json`, embedded and validated at `Load` against `pipeline.schema.json` (point an editor at it with `$schema`), plus Go checks the schema can't express (unique IDs, default adapter in its list). `Resolve`/`ValidateOverride` apply a budget's `budget_pipeline_steps` row. The API serves them at `GET /api/pipelines`; the service that runs a pipeline must check at startup that it knows every step. Pipeline, step and adapter IDs are stored in overrides: never rename one, and bump a pipeline's `version` when its steps change. A model adapter declares `modelKind` (`chat` or `decision`); its step uses the override's model if it's still usable and of that kind, else the owner's default of the kind (`DefaultOf`). A step's `fallback` (file default, budget override) says whether a model adapter tries the owner's other models of the kind when its model fails; `Attempts` turns that into the ordered list a runner chains over (the step's model first, then the kind's others). An adapter's `preferredModels` (provider + slug) come before the owner's default when no model is chosen. A step marked `optional` can be turned off per budget (`enabled` false; `Enabled(step, override)`; `whenOff` tells the UI what happens then); the service that runs it must handle the skip, so only mark steps it does. `rerunOf` names the step a step reruns another way (statement fallback → extract); `ValidateRerun` refuses giving both the same adapter and model
- `ports/auth/` — auth port: `Credentials` in, `Principal` out. `Authenticate` returns `(nil, nil)` for "not my credential". Adapters in `adapters/auth/` (API key, HS256 JWT with `token_version` revocation) depend only on repository ports, so they work with any database adapter. `factory.NewAuthenticators` builds them; an empty `JWT_SECRET` disables JWT auth instead of accepting unsigned-key tokens
- `middleware/` — gin middleware: request metadata, internal auth, user auth (`Authenticate`: 401 on a rejected credential, 503 when the check itself fails), API key scopes (`RequireScopes`), budget scoping, header stripping
- `transport/` + `httpclient/` — protocol-agnostic client (`transport.Client`) and HTTP engine. Call URLs a user typed in only through `transport.NewUserURLClient`, which refuses private addresses unless `ALLOW_PRIVATE_LLM_URLS` is set
- `logger/` — structured logging: `Setup` installs a readable console format locally (`RAILWAY_ENVIRONMENT_NAME` unset/`local`; `NO_COLOR` drops colors) and JSON elsewhere. Log through `logger.Logger(ctx)` so the source line and request context are right. `RequestLogger` logs request/response bodies only with `LOG_HTTP_BODIES=true` at debug level, as redacted JSON up to 4KB; never log a body yourself
- `privacy/` — what a model or a connected agent may see: masked identifiers, the allow list for bank text, safe category words (`SafeCategory`) and which payee names are surely a shop (`SurelyShop`). Cipher and the API both use it. When unsure it must hide; never add a word that is also a person's name or part of an address.
- `errors/` — typed errors and error codes
- `utils/` — context helpers (`MustUserID`, `MustBudgetID`, request metadata), pagination, text cleaning
- `otelSDK/` — OpenTelemetry setup. The Postgres pool's tracer (`adapters/postgres/tracer.go`) times every query into the request's `utils.RequestTiming` and, only inside a traced request, records a span with the SQL text (never parameters); `middleware.ServerTiming` reports the tally

## Re-vendoring (required after ANY change here)

`backend/go.work` builds local services against `shared` source; Docker and CI build each service with `-mod=vendor`, so local builds prove nothing about images. From `backend/`:

```bash
for d in cipher go-pennywise-api ingest; do (cd $d && GOWORK=off go mod vendor); done
(cd cipher && GOWORK=off go build -mod=vendor ./cmd/api)
(cd go-pennywise-api && GOWORK=off go build -mod=vendor ./cmd/api)
(cd ingest && GOWORK=off go build -mod=vendor ./...)
```

## Conventions

- Integration tests (`*_integration_test.go`) skip without `PENNYWISE_TEST_DATABASE_URL`, and Validate runs them against disposable services with `-p 1` to serialize cluster role creation. Run them locally with it set before pushing a change to an adapter. Repository tests use `testPool`/`newSeed` (a migrated throwaway database), never a hand-made table.

- Queries use squirrel with Postgres placeholders: `sq.StatementBuilder.PlaceholderFormat(sq.Dollar)`.
- Services never import `adapters/` or pgx. They take `repository.*` ports; `main` gets them from `factory.ConnectDB`.
- Atomicity: wrap the work in `DBTxn.Do(ctx, func(ctx) error {...})`. The transaction travels in that ctx; every repository call made with it joins, and a nested `Do` joins too. Never start goroutines with that ctx.
- Not found: check `errors.Is(err, repository.ErrNotFound)`, never `== pgx.ErrNoRows` (adapter errors are wrapped). In the adapter, the query helpers and `r.Executor(ctx)` map no-rows; use `orNotFound` to give a lookup its own error, `errNoRows` for explicit lookups and `notFoundError("Tag")` for a write that matched no row. Never `errors.New("... not found")`: services match on `ErrNotFound`.
- Connections run with `jit = off` (`adapters/postgres/db.go`). Compiling the loan views took seconds for milliseconds of work; don't turn it back on.
- Read rows with the helpers in `adapters/postgres/query.go`: `queryAll` (nil when there are none), `queryList` (never nil, for lists clients expect as `[]`), `queryOne`, `queryValue`, `queryMap`, usually with `byName[T]`, which matches columns to fields by name: alias computed columns with `AS`. Write with `r.exec`, `r.execChanged`, or `r.execOne` (a given error when no row matched). A hand-written row loop must end with `rows.Err()`; without it a dropped connection returns a short list as if it were complete.
- A repository method that issues several statements wraps them in `r.InTx(ctx, ...)` (see `payeeRepo.Merge`).
- `transactions.status` may be NULL on legacy rows: always select `transactionStatus` (`adapters/postgres/transaction.go`), which maps NULL/empty to `MANUAL`. Never select the bare column.
- Status columns with rules (`transactions.status`, `inbound_messages.status`) change only through a guarded repo method (`TransitionStatus`, `Transition`, `RecordReport`) that writes from the status the caller read and reports whether it moved. The allowed moves live on the model type (`CanMoveTo`); check them in the service first.
- Budget isolation: repos take `budgetId` explicitly; read-only agent queries rely on Postgres RLS via `app.budget_id`, not on Go code.
- Budget access is `budget_members`, not `budgets.user_id` (which stays the owner: one per budget, never changed or removed). `BudgetIdMiddleware(BudgetMemberRepository)` refuses non-members (403) and any non-GET/HEAD/OPTIONS from a viewer (403 `BUDGET_READ_ONLY`), and puts the role on the context (`utils.BudgetRoleFromContext`, a plain context value, deliberately not in `RequestMetadata`, so it never travels to another service or into a job). `RequireBudgetRole(...)` after it limits a route to roles. Selection (`is_selected`) is per member in `budget_members`; `budgets.is_selected` is no longer read. Queries that mean "the budget's people" join `budget_members` (push tokens); ones that mean "whose AI keys" join `budgets.user_id`.
- Internal trust comes only from `utils.VerifiedInternalFromContext` (set by `middleware.InternalRequestAuth`). Never trust raw headers.
- Header names (`utils/context.go`; read and written in `utils/requestHeaders.go`): `X-Correlation-ID`, `X-Caller-Service`, `X-Origin-Service`, `X-Internal-Token`, `X-Internal-Service`, `X-Service-Name`, `X-Budget-ID`.
- Outbound: transport injects the canonical headers and `X-Internal-Token` from context; seed contexts with `utils.WithInternalAuthToken`.
- Service auth: each service sends its own `INTERNAL_AUTH_TOKEN`; receivers verify it against `SERVICE_TOKENS` (`name:token,...`) and take the caller's name from the matching token, not from `X-Caller-Service`. With `SERVICE_TOKENS` unset, the receiver's own `INTERNAL_AUTH_TOKEN` is the only accepted token (the old shared-token setup, callers indistinguishable). A service principal never carries a user.
- `StripInternalHeaders` removes internal headers from responses; keep it in each ingress chain.
- Job handlers must be idempotent because a claim can be delivered more than once. Use the stable job ID for retries.

## Key files

| Purpose | Path |
|---------|------|
| Transaction repo + `transactionStatus` | `adapters/postgres/transaction*.go` |
| Query helpers (`queryAll`, `byName`, `execOne`) | `adapters/postgres/query.go` |
| Connect / pool | `adapters/postgres/db.go` |
| Base repo, `Executor(ctx)`, `InTx` | `adapters/postgres/repository.go` |
| `DBTxn`, tx-in-ctx, not-found mapping | `adapters/postgres/tx.go` |
| Driver selection, `Repositories` | `factory/repositories.go` |
| Context helpers, header consts, `RequestMetadata` | `utils/context.go` |
| Internal auth middleware | `middleware/internalRequestAuth.go` |
| Budget scoping middleware | `middleware/budget.go` |
| Outbound client | `transport/client.go`, `httpclient/transport.go` |
