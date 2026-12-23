# AGENTS.md — cipher

Go service: email classification pipeline (Temporal activities + HTTP) and the chat agent runtime.

## Commands

```bash
make run            # API server (cmd/api), default PORT 5160
make run-backfill BACKFILL_ARGS="-data path"
make test           # go test ./...
make check          # fmt + vet + test
make vendor         # GOWORK=off go mod vendor (re-run after shared/ changes)
```

Docker and CI build with `-mod=vendor`; verify with `GOWORK=off go build -mod=vendor ./cmd/api`.

## Layout

- `cmd/api` — HTTP server, DI wiring, LLM provider registry. It no longer connects to Temporal; `internal/temporal` and `internal/handler/workflow.go` are kept but not wired in.
- `cmd/backfill` — one-off backfill tool (payee rules, embeddings, extraction). The only user of `OLLAMA_URL`: it has its own Ollama client; the server only runs users' models.
- `cmd/backfill-sources` — moves `transactions.raw_bank_text` into `transaction_sources` (statement lines also take amount, direction, date and account from their `statement_imports` row) and learns `counterparty_aliases`, all in one DB transaction (`-dry-run` rolls back; a re-run re-parses every existing source and updates it only if the parsed fields changed). It parses statement lines only: alert emails are skipped and their sources left alone. Uses `db.Pool` directly. Doesn't embed aliases.
- `internal/service` — the old email flow's prediction (`prediction.go`, prompts in `prompts.go`), statement extraction (the older text-based `/api/statements/extract`), category descriptions. `MatchKeysFor` builds payee-rule and embedding keys for both lookups and what's stored (also `cmd/backfill`).
- Optional message steps (verify, lookup, predict) that a budget turned off are skipped when the next job is queued (`sendEntities` in `worker/steps.go`), and each handler checks again for jobs queued earlier; with predict off, a memory miss is parked for review. A statement whose fallback is off keeps its first read.
- `statement.extract` job (`internal/worker`, `readStatement`): the budget's `extract` step reads the PDF, `internal/statementcheck` checks the rows against the printed balances and totals (a section is verified only with a known bank/card kind, since a fully flipped read fits the other kind, and balances alone verify only when they cover every row), and when they don't check out (or nothing was printed to check against) the `fallback` step reads it again and the better read is kept. Both steps pick from the same readers (`statementReaders` in `factory/selector.go`; `rerunOf` in `statement.json`, and the API rejects giving both the same adapter and model). Each reader is a `ports.StatementImport` returning rows. `internal/statementpdf` opens the PDF (tries the passwords, renders pages, or `pdftotext` for the `llm` reader, which sends one page of text at a time). The `export` reader (`bankexport`, extract step only, no model) reads a bank's CSV export (and HDFC's `~|~` card export): columns found by header name, direction from the debit/credit columns, a Dr/Cr column or the amount's sign; a bank's opening/closing from the balance column, a card's dues, opening/closing, points and EMI plans from the summary lines around the rows (`card.go`). The first non-row line after the rows ends the table: the EMI table has dates and amounts too. Each row records its `line` (1-based record index; the web app's `parseExport` counts the same way, so change both together). It refuses a PDF. A file that isn't a PDF gets no fallback. Default models come from each adapter's `preferredModels` (glm-ocr, qwen3.5:9b); `STATEMENT_IMPORT_*` env vars are unused.
- `receipt.read` job (`worker/receipt.go`, `adapters/receipt`): the model only copies what a receipt prints and picks categories; the sums are in `shared/receipt`. Photos are turned by their EXIF note first, since models misread sideways ones. Keep items out of payloads, results and logs: jobs are never cleared, and deleting a document must delete what was read. Cipher can't open users' PDFs through `/api/documents`; it uses `/api/transactions/:id/receipt/files/:docId`, which works only while a reading is under way. A bill added on its own is the same job with `uploadId` set: it saves the reading on `receipt_uploads` and queues `receipt.save`, and go-pennywise-api makes the transaction. `cmd/receipt-try` runs the same code on local files. `cmd/receipt-try/samples.py OUT --check` makes rough made-up bills (creased, faded, stained, cut off) and marks the answers; run it after changing a receipt prompt or model, and test with bills like those, not clean ones.
- The `glm_ocr` reader (`localocr`) renders the PDF with poppler's `pdftoppm` (in the Docker image) into a temp folder and asks the OCR model for each page as JSON in a schema's shape (Ollama structured outputs via `ChatRequest.Format`). Page 1 decides card or bank (the PDF's text, else an OCR text read), which picks the layout in `rows.go`: bank asks for amount and balance and takes the direction from the balance's change; card asks for rewards and amount and takes it from the points' sign, then the amount's "+"/"Cr". Never ask for withdrawal and deposit: the model can't tell which column an amount sat in and copies one row's guess down the page. Fields are listed in the page's column order and the schema is written by hand, because the model fills them in order and a Go map sorts keys. The header (account number, period, balances, dues, points summary) and EMI plans aren't read; the `llm` reader reads them. A locked PDF is opened with the typed password (sealed in the payload; `openTypedPassword` opens it, and still takes a plain `password` from older jobs) or the budget's saved ones (loaded from `account_statement_passwords` and opened with `LLM_CREDENTIALS_KEY` when the job runs, never carried in the payload), no password tried first so an unlocked PDF isn't credited to an account; the one that worked goes back as `OpenedWith`. Log counts only, never OCR text: it's the user's statement. It reports progress through `internal/progress`; job handlers bridge that to the job (`withJobProgress`), so adapters never import `jobrunner`. The rows go to the API as `statement.save`.
- `internal/agentrun` — the chat agent's run service: builds a run's request from the conversation, runs the agent, titles new conversations.
- `internal/client` — the user embedder (Ollama or OpenRouter, 1024 dims). Callers bound each call.
- `internal/resolver` — builds the client for one saved model from its key (chat, embedding, decisions) and caches it per model (so each usage row carries `model_id`). The only place that decrypts a key or picks a provider's client, and where each client is wrapped to record its calls in `llm_usage`.
- `internal/privacy` — what a model may see. `ObservedLLM`, `maskedDecisions` and `maskedEmbedder` (built in `internal/resolver`) filter every call through a `Session`: identifiers and credentials become aliases that are turned back in the answer, notes are dropped, and the model's own rule for the task (`user_llm_models.privacy`) can hold back rows or amounts. The task comes from the call's purpose, so label every new call; an unlabelled one follows the assistant's rule. A model that is `off` for a task is passed over by `userllm` and `shared/pipeline`.
  - A new agent tool returns rows unless its name is in `totalsTools`; add it there only if it never shows a single transaction.
  - Never put message text, extracted fields or tool results in a log or span yourself. Spans go through the `Session`; logs are exported too.
- `internal/llmusage` — one `llm_usage` row per model call, written by the resolver's wrappers (`clients.go`) through the `Recorder` port, failed and cancelled calls too, never prompt or response text. Callers don't record; they label: `WithPurpose` (unlabelled is `other`; embeddings are always `embedding`), `WithAgentRun`, `WithPromptVersion`. The row is written before the call returns (or the stream closes), so a run's rollup sees all its turns. Also the old flow's per-activity `Collector`.
- `internal/categorymatch` — the one way a model's category name resolves to the budget's: exact, then without emoji and case, then trigram (score ≥ 0.45, lead ≥ 0.10 over the runner-up). `PromptList` renders the categories (with descriptions) for a prediction prompt; both prediction flows use it.
- `internal/emailtext` — email HTML to text. `Plain` feeds models, dedupe hashes and lookup keys (changing it changes stored keys); `Display` keeps line breaks for people.
- `internal/temporal` — `PredictionActivity`: `ParseEmail`, `PredictEmail` (plus legacy batch `ParseEmailData`, `Predict`).
- `internal/ports` — port interfaces for the message pipeline, one per step. `internal/adapters/<kind>` — their implementations: `regex` (check), `decisions` (check, verify), `llm` (check, extract, predict; its prompts are in `prompts.go`), `alias` (lookup).
- `internal/factory` — `MessagePipeline` picks a step's adapter per budget and job from `pipeline.Attempts`. Each step's adapters are one table in `selector.go`, keyed by the adapter ID in `shared/pipeline/pipelines/message.json`; startup fails if the file names a step or adapter the table lacks (create is go-pennywise-api's). A step with fallback on runs a chain that moves to the next model when one fails.
- Message steps are wrapped by `withEarlierChoice` (`worker/earlier.go`): a step that already queued a next job (an earlier attempt) completes pointing at it instead of asking the model again, and one that only queued `statement.fetch` finishes the statement route. `createTransaction` parks a read with no amount, date or debit/credit direction (`missingDetails`), so verify being off can't book them. Predictions carry the matched `categoryId`; aliases only match assignable categories.
- `internal/worker` — job worker. Model-calling handlers (message received/extract/verify/predict, `statement.extract`) are wrapped by `withAgentRun` (`agentrun.go`): one `agent_runs` row per job (agent_key `pipeline`, the budget owner's), its id saved on `jobs.agent_run_id`, retries resume the same run, every model call linked to it in `llm_usage`; the run's totals count every call, not only `agent_turn`. Recording never fails the job. One handler per message pipeline step (`message.received`, `.extract`, `.verify`, `.lookup`, `.predict`). Handlers get the step's adapter from `factory.MessagePipeline`, call it and queue the next job. Off without `JOB_DRIVER`. Lookup runs `adapters/alias`, an exact `CHANNEL | MERCHANT` match against `counterparty_aliases`; a miss goes on to predict. Nothing in the pipeline parses email with rules: extract reads the details, and verify (one decisions call) checks them and picks channel, VPA, ref and a missing account. Decision models can only choose, so verify offers candidates found by shape in the text (`adapters/decisions/candidates.go`, no bank wording). A UPI alias is keyed on its VPA, then tried by name for older aliases (`narration.LookupMerchant`). A lookup hit's confidence is 1 for a MANUAL alias and 0.8 for a learned one; an alias whose category is Uncategorized is a miss. Extract keeps a message's clock as UTC; `messageSource` reads it in `narration.BankZone`. Keep the source row's `merchant` that same key.
- Statement PDFs need a positive sender verdict before download.
- Before automatic booking, check the extracted amount and any account digits against the cleaned email, even with Verify disabled. Mismatches get a manual review draft.
- Review: details that fail verify always park as `needs_review` through `park()`; low-confidence check and verify answers do only with `MESSAGE_REVIEW_PARK=true`, and are otherwise logged as "would park for review". An adapter with no score (regex) leaves `Confidence` nil, which never parks. `reviewThreshold` is in `worker/handlers.go`. The report carries `review.resume`, the next job with a fresh `RunID`; without that the rest of the run shares idempotency keys with the parked one and its final report is dropped. Predict parks only when it has no category (`parkNoCategory`); a low-confidence one is created unapproved and handled in Prediction review. A step that fails on its last attempt parks too (`stepFailed`), resuming at the same step. Each park sets `review.reason` (`model.MessageReviewReason`) and, once the details are read, `review.draft` for the API to finish (`worker/review.go`).
- Predict (`adapters/llm`): a reply with no category of the budget is asked once more. For a UPI payment that looks like it went to a person, `history.go` adds what similar past payments were for, and code (not the model) sets the payee from it. Try prompt changes against the local model, not only the tests.
- `message.choice` is a person's adapter or model for one step of one rerun; handlers put it in ctx with `pipeline.WithChoice` and the factory applies it.
- `internal/handler` — Gin handlers; `internal/config` — env parsing (only `main`s call `config.Load`; pass values in); `internal/progress` — step reporter for heartbeats.
- `agent/runtime` — tool-calling loop (`agent.go`). `PublishChatEvent` is the one writer of chat events (to `model.AgentEventsRedisStream`). When a run finishes, `RecordRunResult` (`runresult.go`) saves its tool calls as `tool_invocations` (input and output bounded to 32 KiB) and sets the run's metric columns, rolled up from its `agent_turn` rows in `llm_usage` (the source of truth). Replay reads `tool_invocations`, and `metadata.toolCalls` for runs from before. `agent/tools` — tools + `query.go` (shared filters, read-only tx). `agent/memory` — observations, token budget. `agent/context` — system prompts. `agent/llm` — client, registry, `providers/` (anthropic, openai, openrouter, lumo, ollama). `agent/decisions` — the Decisions client interface, `Probe`, and `providers/openrouter.go` (the one Decisions HTTP client).
- `agent/handler` — `ProcessStream` folds a model's stream chunks into one step result; the runtime publishes events from its callbacks.

## Email pipeline

- Per email, one activity each: `ParseEmail` (LLM extraction), `PredictEmail` (payee rules → pgvector semantic search → LLM fallback). Data problems return `Skipped`; infrastructure errors return errors for Temporal retry.
- **Models are the budget owner's own**, set in the web app's Settings → AI: keys in `user_llm_providers` (one per provider) and models in `user_llm_models` (kind `chat` or `decision`, one default per kind; one key can back several models). `internal/userllm.Resolver` is the one `llm.LLMResolver`: it reads the budget from ctx, builds a chat client per enabled key (that key's first chat model, the default's key first) through `internal/resolver`, which decrypts keys with `LLM_CREDENTIALS_KEY`, and caches per budget until a model or key changes. There is **no server-key fallback**: no usable chat model returns `userllm.ErrNotConfigured` (`AI_PROVIDER_NOT_CONFIGURED`), which the email activities make non-retryable so the workflow parks the email. A requested provider the user hasn't configured (memory observer, `AGENT_TITLE_MODEL`, the chat's model picker) falls back to their default chat model.
- A message the check step calls `statement` skips extraction: an email with a PDF attachment queues `statement.fetch` on ingest's queue and ends as outcome `statement` (unless the statement pipeline's optional `email` step is off for the budget: then nothing is fetched, uploads only); one without a PDF ends as `not_transaction`.
- Models read `Message.Text()`, the email's subject above its body. Regex rules, reference candidates and a transaction's amount check use the body alone; a bill's amount may be in either.
- A message the check step calls `bill` (and not a transaction) goes to extract, which calls `ExtractBill` and queues `bill.save` for the API. The amount must appear in the email and a due date must be stated, otherwise it ends as `not_transaction`; never guess either. An unverified sender's bill isn't read.
- LLM steps (`parse:extract`, `predict:summarize`, `predict:llm_fallback`, `statement:extract`, `category:describe`) go through `chatWithFallback`, which tries the default chat model's key first, then the user's other keys; any error falls through to the next.
- User Ollama and Lumo URLs and decision-model endpoints are user input: their HTTP client (`transport.NewUserURLClient`) refuses non-public addresses at dial time. `ALLOW_PRIVATE_LLM_URLS=true` turns that off for single-user self-hosting only. Lumo (`lumo-tamer`, chat only) is a self-hosted key like Ollama: base URL required, API key optional, same client.
- Jev has no adapter of its own: a `typesafe` key with a decision model at `https://api.typesafe.ai/v1/systemone` runs through `agent/decisions/providers/openrouter.go`, which speaks the same request. TypeSafe keys can't run chat or embedding models. Settings → AI's model test probes a decision model through that same client (`decisions.Probe`).
- Embeddings use the budget owner's default `embedding` model (Settings → AI, OpenRouter or Ollama keys only). It must return 1024 dimensions. There's no fallback to other models: stored pgvector rows are only comparable to vectors from the same model.
- LLM category resolution goes through `categorymatch.Match`. In the old flow, no match returns `CATEGORY_LOOKUP_FAILED` as non-retryable, so the workflow parks the email on `retry-predict` immediately; in the job pipeline the message parks for review (`no_category`).
- Every LLM/embedding call is bounded by `CIPHER_LLM_CALL_TIMEOUT` (default 3m): `main` passes it to the prediction service and the pipeline factory, which bound their calls. Decision calls use the adapter's own 15s. `withHeartbeats` heartbeats at activity start and at each `progress.Report` step.
- Each call is recorded in `llmusage` (provider, model, tokens, duration, `Failed`) and returned in `llmCalls` on the activity result, including failed attempts. Separately, every model call anywhere is an `llm_usage` row (see `internal/llmusage`).

## Agent invariants

- **Tool failures are results, not errors.** `toolErrorResult` sets `IsError` so every `tool_use` gets a `tool_result`. Out-of-budget calls get `refusedToolResults`; budget exhaustion takes a tools-disabled final turn (`finalAnswerTurn`).
- **Strict tool args.** Decode only via `decodeToolArgs` (`DisallowUnknownFields`). Unknown keys must error, not be ignored.
- **Filters live in one place.** Add filters to `entityFilters.apply` (`agent/tools/query.go`), not to individual tools. `get_spending_summary` applies the same scope to its total and grouped queries.
- **Tags** are `transactions.tag_ids UUID[]`. Join with `tg.id = ANY(t.tag_ids)`; any-of uses `&&`.
- **Isolation is in Postgres.** Query tools set the budget with SET LOCAL. Free-form SQL requires a verified AGENT_DB_URL role with RLS and without set_config or session advisory locks. Otherwise only parameterized query tools are available.
- **Prompt version.** `PromptVersion` hashes the static prompt, the dynamic template and the tool definitions; any edit to them is a new version in `agent_runs`/`llm_usage`.
- **Token counts.** `Usage.InputTokens` is every prompt token, cached or not; the Anthropic provider adds its cache reads and writes back in. Keep that true for a new provider, or the cache-hit ratio breaks.
- **Prompt caching.** `SystemPromptStatic` must stay byte-identical across requests (cache prefix). Varying content (date, memory, budget id) goes in `SystemPromptDynamic`. Keep tool registration order stable (`cmd/api/main.go`); the Anthropic provider caches the tool array and the static system block.
- **Context budget.** `messageTokens` = 8000. `enforceTokenBudget` first shrinks old tool-result bodies, then drops assistant/tool-call groups oldest-first. Never split a `tool_use`/`tool_result` pair.
- **Observation timestamps** come from transcript times; `repairObservationTimes` clamps anything the observer invented. Do not ask the model to produce times it was not given.

## Key env vars

| Var | Purpose |
|---|---|
| `LLM_CREDENTIALS_KEY` | base64 32-byte key that opens user provider keys; same value as the API |
| `ALLOW_PRIVATE_LLM_URLS` | let user Ollama URLs reach private addresses (self-hosting) |
| `CIPHER_LLM_CALL_TIMEOUT` | per-call timeout (default 3m) |
| `AGENT_TITLE_MODEL` | title model (`provider/model`), resolved against the user's providers |
| `AGENT_MAX_TURNS`, `AGENT_MAX_TOOL_CALLS` | run budgets (0 = built-in defaults) |
| `AGENT_TIMEZONE` | IANA zone for "today" (default process local) |
| `AGENT_DB_URL` | least-privilege read-only DB for agent SQL tools |
| `DATABASE_URL`, `REDIS_URL`, `PENNYWISE_SERVICE_URL`, `INTERNAL_AUTH_TOKEN`, `SERVICE_TOKENS` | infrastructure |
| `OLLAMA_URL` | `cmd/backfill`'s own Ollama; the server never reads it |

## HTTP routes (cmd/api)

- Budget-scoped (`X-Budget-ID`): `/api/email/extract` and `/api/predict` (go-gmail only), `/api/embeddings/transaction`, `/api/categories/describe`, `/api/statements/extract`, `/api/llm/models/test` (tiny call to a chat model, or one decision question at a decision model's endpoint, with the owner's saved key; with `modelId`, records the result on that model), `POST /api/agent/runs`. Cipher has no get or cancel route for runs: the API's `CancelRun` calls `POST /api/agent/runs/:id/cancel`, which 404s.

## Key files

| Concern | Path |
|---|---|
| Wiring, routes, worker | `cmd/api/main.go` |
| Old flow: provider fallback chain, match keys | `internal/service/prediction.go` |
| Category name matching | `internal/categorymatch/` |
| Per-user LLM resolver | `internal/userllm/` |
| Per-model clients (chat, embedding, decisions) | `internal/resolver/` |
| Adapter tables, selection and chains | `internal/factory/` |
| Activities, error classification | `internal/temporal/activities.go` |
| Config / target parsing | `internal/config/config.go` |
| Agent loop, tool errors | `agent/runtime/agent.go` |
| Tools, filters, RLS tx | `agent/tools/query.go`, `agent/tools/tool.go`, `agent/tools/getSpendingSummary.go` |
| Token budget, observations | `agent/memory/memory.go` |
| System prompts | `agent/context/prompts.go` |
| Anthropic prompt caching | `agent/llm/providers/anthropic.go` |
