# Goals

The autopilot works these top to bottom, one at a time. Each goal gets its own branch off `dev`, pushed to `origin`. You open the PRs.
Edit freely: reorder, delete, add. Only goals under **Queue** are picked up. Progress is tracked outside this file, in `.claude/autopilot/state.json`.

Rules for every goal:
- Never push to `dev`. Work on the goal's branch and push only that branch.
- No Claude attribution in commits (no Co-Authored-By, no "Generated with").
- No Railway deploys. No EAS/Android builds.
- New migrations: number them after the highest one on `dev`, and start the PR description with **⚠️ Migration — needs review**.
- Follow the `AGENTS.md` of every directory you touch. Changed `backend/shared` → re-vendor every Go service.
- Run the tests of every service you touched before pushing.
- End with a ready-to-paste PR title and description (what changed, why, tests run, what couldn't be run).
- Stuck on a decision only the user can make → don't guess. Push what's done and end with the question.

Sources: `docs/Agent Build Order.md` (ABO), `docs/Agent Proposals — Pennywise design spec.md` (spec).

## Queue

### U1. Untangle `backend/shared`
Follow `.claude/skills/untangle-codebase/SKILL.md` scoped to this directory. Pre-answered step 1: do **Tests** (not Comments). Skip the question.
Put the decision log in the PR description. Re-vendor every Go service.
Done when: the skill's "done when" list holds and every Go service builds and passes tests.

### U2. Untangle `backend/ingest`
Same as U1, scoped to `backend/ingest`. Depends on U1 (build on its branch if U1 isn't merged).

### U3. Untangle `backend/cipher`
Same as U1, scoped to `backend/cipher`. Depends on U1 (build on its branch if U1 isn't merged).

### U4. Untangle `backend/go-pennywise-api`
Same as U1, scoped to `backend/go-pennywise-api`. Depends on U1 (build on its branch if U1 isn't merged).

### U5. Untangle `react-frontend`
Same as U1, scoped to `react-frontend`.

### U6. Untangle `android-frontend`
Same as U1, scoped to `android-frontend`. No EAS builds; typecheck and tests only.

### G1. Refresh tokens can be revoked
Source: spec §12. `authService.RefreshToken` has its revocation check commented out (`go-pennywise-api/internal/service/auth.go`).
Done when: a revoked or logged-out refresh token is rejected, with a test that proves it; logout revokes.

### G2. Find and fix why prompt caching writes nothing
Source: ABO phase 0. `cacheWriteTokens` is 0 on agent runs.
Log `cacheable_prefix_tokens` beside the existing token counts. Work out which failure it is (prefix under the model's minimum, or changing content before the breakpoint) and fix it.
Done when: a test shows cache writes on the second turn of a conversation; the PR explains the cause.

### G3. Agent run metrics as columns, plus tool_invocations
Source: ABO phase 0. ⚠️ migration.
Promote out of `agent_runs.metadata`: `stop_reason`, the four token counts, `cost_micros`, `prompt_version`, resolved provider and model, turn count, tool-call count. Add a `tool_invocations` table for tool input and output.
Done when: every new run fills the columns; cost per run and cache-hit ratio are one SQL query each (put both queries in the PR).

### G4. Eval harness: cases and golden set
Source: ABO phase 1. ⚠️ migration.
`eval_cases` (question + the SQL that proves the answer) and `eval_results` (per `prompt_version` × model). Generate the golden set from existing transactions, so answers are computed, not written by hand.
Done when: a command generates the cases for a budget; tests cover the generator.

### G5. Eval harness: runner and failure report
Source: ABO phase 1. Depends on G4 (build on its branch if G4 isn't merged).
Run the agent over the cases, score answers against the SQL result, classify failures: wrong filter, wrong date range, right query with a wrong summary, tool-loop exhaustion.
Done when: one command prints an accuracy number and failure counts per class for a prompt version and model.

### G6. MCP server exposing Pennywise
Source: ABO parallel track. Wrap the existing agent tool registry as an MCP server, budget-scoped, read-only.
Done when: it can be added to Claude Desktop and answers a spending question; setup steps are in cipher's `AGENTS.md` or README.

## Waiting on you

Not picked up until you move them into the Queue.

- **Agent proposals** (spec rollout 01–05: schema and grants, `propose_payee_rule` tool, shadow-mode job, API and React card, widget). Later.
- **Fact + provenance contract** (ABO phase 2). Needs the Agent Memory Blueprint, which isn't in the repo, and the decision on minimal vs full form. Also covers the two observer fixes (stamp date/time on write; stop persisting computed totals).
- **Connectors: INDmoney, then Kite** (ABO phase 3). Needs OAuth app registration and accounts.
- **The join** (ABO phase 4). After connectors.
- **Let the agent act** (ABO phase 5). After proposals and the eval harness.
- **Postmortems** (ABO parallel track). Your writing; a goal could draft them from git history if you want.

