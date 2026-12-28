# cipher

Cipher is Pennywise's classification and AI service. It reads bank messages, statements and receipts, works out the payee, account and category, and hosts the budget agent.

It takes work from the Postgres job queue. See [docs/job-queue.md](../../docs/job-queue.md) for the flow and [AGENTS.md](AGENTS.md) for the rules.

## Routes

- `POST /api/categories/describe`, `POST /api/statements/extract`, `POST /api/llm/models/test`
- `POST /api/embeddings/transaction`
- `/api/agent/runs` — agent run execution (dispatched from `go-pennywise-api`, which owns persistence)

Agent streaming deltas are published to the Redis stream `pubsub`; the Go API rebroadcasts them to budget-scoped websocket clients.

## Run

```bash
cp .env.example .env
make run                 # API server on PORT (default 5160)
make run-agent           # local agent runtime
make run-backfill        # backfill embeddings; BACKFILL_ARGS="-data path"
make run-embed-entities  # embed budget entities; requires BUDGET_ID
make test && make check
```

Requires a reachable Ollama endpoint (`OLLAMA_URL`); it is intentionally not part of the compose stack — run `ollama serve` on the host.

## Layout

- `cmd/api`, `cmd/backfill` — entry points
- `internal/service/` — message, statement and receipt pipelines
- `internal/agent/` — agent runtime: `runtime/` (loop + streaming), `run/`, `llm/providers/` (ollama/openai/anthropic/openrouter/lumo), `tools/`, `conversation/` (a chat's context), `context/` (prompts)

## Environment

`DATABASE_URL` (shares the main Postgres), `OLLAMA_URL`, `PENNYWISE_SERVICE_URL`, `REDIS_URL`, `INTERNAL_AUTH_TOKEN`, `LLM_CREDENTIALS_KEY` (same as the API's), `ALLOW_PRIVATE_LLM_URLS`, `OPENROUTER_API_KEY` (embeddings only), `PORT`.

Chat models (email parsing, statements, the agent) run on each user's own AI provider keys, which they add in Settings → AI. The server's keys are never used for them.

### Lumo provider

Lumo is a user provider like Ollama: in Settings → AI, add a Lumo key with the URL of your own [lumo-tamer](https://github.com/ZeroTricks/lumo-tamer) (a trailing `/v1` is accepted; the key is optional, for when lumo-tamer's authentication is on), then add chat models such as `lumo-max`. The URL must be reachable from Cipher and, unless `ALLOW_PRIVATE_LLM_URLS=true`, a public address. Lumo serves chat models only. The old `LUMO_BASE_URL` / `LUMO_API_KEY` / `AGENT_PROVIDER=lumo` env vars are no longer read.

The provider uses the Responses API with `reasoning.effort: high` and forwards `response.reasoning_text.delta` to the agent chat. To display thinking text, set `server.reasoning.surfaceThinking: true` in [lumo-tamer](https://github.com/ZeroTricks/lumo-tamer) (under `server`, not at the YAML root). Enable `server.customTools.enabled: true` for agent tools; upstream describes custom tool support as experimental. `AGENT_TITLE_MODEL` can name it too (`lumo/lumo-max`).

If lumo-tamer reports that the daily premium-model quota is exhausted, Cipher retries once with `lumo-lite`. For streamed requests, this happens only before any answer, reasoning, or tool output has been emitted. Agent runs keep using `lumo-lite` for subsequent tool turns after a successful fallback.
