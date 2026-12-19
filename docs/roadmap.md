# Pennywise product roadmap

19 December 2026 · Proposed delivery order

**Goal** — Two partners can run one household budget, trust the numbers and delegate routine work to an agent they control.

**Start here** — Make moving money between categories a single, auditable action. This solves a frequent household task and captures the decisions the agent will need to learn from.

| Order | Milestone | What the household gains |
| --- | --- | --- |
| 1 · Now | [Balances and history](#1-balances-and-history) | Explain a balance, verify it against a statement and undo a mistake. |
| 2 · Next | [Shared finances](#2-shared-finances) | Track both partners' money, assets and debt in one budget. |
| 3 | [Payments and imports](#3-payments-and-imports) | See what's due, what's owed and whether the data is current. |
| 4 | [Goals and planning](#4-goals-and-planning) | Turn real goals into monthly targets and test decisions before committing. |
| 5 | [Agent assistance](#5-agent-assistance) | Get evidence-backed suggestions from receipts, corrections and spending patterns. |
| 6 | [Limited automation](#6-limited-automation) | Delegate repeatable actions within explicit limits and inspect every outcome. |
| Later | [Investment connectors](#later--investment-connectors) | Bring investment history and holdings together when connector work starts. |

The [decision log](product-decisions.md) records the scope of all 15 discussions. The sequence and release checks below are recommendations. Items marked **Open** still need a product decision. The milestones group related work and can overlap where their inputs are ready.

## 1. Balances and history

**First three changes, in order**

1. **Balance verification passed on synthetic data.** The review fixes landed on `fix/invariants` in `d45076c2`. The money integration tests passed. On a disposable database, the migration runner blocked duplicate monthly assignments and preserved both rows. After resolving the conflict, the upgrade from 39 to 42 and rollback and reapplication of 42 passed. The [upgrade test](../backend/shared/adapters/postgres/balance_migration_integration_test.go) compares monthly balances across the upgrade from 39. December stayed unchanged. January's stale ₹500 became ₹400 because a ₹100 purchase had been missed. February carried balances forward without activity. March's uncategorized ₹75 expense reduced Ready to Assign. Category totals including Ready to Assign matched on-budget accounts at each cutoff. No personal data was tested.
2. **Atomic moves implemented locally.** Web and Android send a single move to the API, including moves to or from Ready to Assign. Migration 43 adds a shared history for assignments and transaction changes. The first version records API as the source. Distinguishing client, agent and job origins and tracking the payer separately remain open.
3. **Move undo implemented locally.** Budget history shows the changes and lets editors and owners preview a reversal. The API rechecks versions and records undo as a linked operation. Transaction and bulk edit reversals remain open.

**Start collecting planning history early.** Capture the original monthly plan the first time assignments bring Ready to Assign to zero, with a manual override. Preserve it through later moves. Earlier months without a baseline should show that gap.

**Reconcile and verify.** Derive balances from assignments and eligible transactions. In Reconcile, show statement matches and closing balance verification separately. Check transfer pairs and distinguish a generated counterpart from independent bank confirmation. Recheck affected periods after backdated changes.

Measure read performance before adding rebuildable category snapshots. Bank checkpoints verify account totals. Category snapshots accelerate calculations. Neither replaces the underlying records.

**Release check** — Move ₹1,500 from Dining to Groceries. A failed second write leaves both categories unchanged. A successful move preserves total assignments and Ready to Assign. Undo restores both sides and leaves a trace. Recategorizing an older purchase updates later category balances without changing the bank balance.

[Reconciliation and invariants](product-decisions.md#2026-12-19--reconciliation-and-financial-invariants) · [Audit and undo](product-decisions.md#2026-12-19--audit-and-history)

## 2. Shared finances

Build on the existing owner, editor and viewer roles. Use the history from milestone 1 for household changes.

- **People and accounts.** Support one or more owners without percentages. Record the payer or income recipient independently of the account and editor. Default to the sole owner when appropriate, allow corrections and show unknowns explicitly. Keep allocations shared. Filter reports by person and count joint assets once.
- **Privacy.** Retain imported emails and statements indefinitely. The connecting member controls original document sharing. Enforce the same choice in document views, exports and agent access. Apply privacy settings per model and task before external calls, including memory, tools and traces. Default to exact amounts when needed with identifiers masked. Offer aggregate-only and no-amount modes.
- **Assets.** Use dated manual valuations for tracked assets. Separate changes in value from deposits, withdrawals and spendable income.
- **Linked loans.** Allocate one imported debit across loans using configured rupee amounts. Keep independent principal balances and dated rate and EMI changes. Review mismatches, reconcile with lender balances and handle prepayments, term changes and closure. Allow historical corrections without duplicating the debit.

The loan work can start after milestone 1 without waiting for household reports.

**Open** — Decide how to assign existing accounts, establish balances for loans already in progress and handle access to old history and active integrations after membership changes.

**Release check** — A partner can correct a shared expense without changing who paid it. A private statement stays private. A combined EMI appears once in spending and updates two loan balances. A later rate change leaves earlier months intact.

[Shared finances](product-decisions.md#2026-12-18--shared-finances) · [Accounts and loans](product-decisions.md#2026-12-18--accounts) · [Privacy and security](product-decisions.md#2026-12-19--privacy-and-security)

## 3. Payments and imports

Use email as the primary input. Start with a refund that someone marks as expected, then reuse the tracking for reimbursements, money lent and upcoming bills.

- Show sync status, last successful check, last import and failures separately. Support reconnect, retry and historical backfill without duplicate entries. Flag incomplete data in forecasts and reports.
- Add a **Money owed to me** view. Track expected amounts, optional due dates, matching credits and overdue items. Never infer debts between partners.
- **Credit card EMI conversions.** Link the purchase, conversion credit and installments. Preserve statement entries and any money budgeted upfront. Flag missing credits for review.
- Ask once before monitoring a newly detected recurring pattern. Filter subscriptions within recurring expenses. Deliver alerts through Android push and the in-app notification centre.

**Open** — Confirm how bill emails replace estimates, how partial credits and card repayments match, and when to remind users about manual payments versus autopay. The proposed default keeps forecasts separate from posted transactions and distinguishes the statement amount due from new purchases.

**Release check** — An expected payment, reminder, bank email and replay of the same import produce one actual payment. A missing email during a sync outage leaves the payment unconfirmed. A purchase and matching EMI conversion credit cancel out. Importing the statement twice counts each posted installment only once.

[Transactions](product-decisions.md#2026-12-18--transactions) · [Bills and subscriptions](product-decisions.md#2026-12-18--bills-and-subscriptions) · [Card debt](product-decisions.md#2026-12-18--debt-management) · [Integrations](product-decisions.md#2026-12-19--integrations)

## 4. Goals and planning

Build calculations and editable previews first so the agent can reuse them.

- Derive category targets from outcomes such as six months of expenses or loan payoff by year ten. Ask about meaningful preferences at setup. Count existing savings and scheduled payments once.
- Compare original allocations, money moved, final allocations and actual spending. Offer month-end overspending review. Carry any unresolved deficit into the same category exactly once.
- Show the seven agreed financial health indicators with inputs and trends. Preview future months and 30-, 60- and 90-day account balances. Highlight shortfalls, minimum balances and potentially idle cash after commitments and reserves.
- Save what-if scenarios with editable assumptions. Compare cash flow, emergency coverage and goal dates against the live plan. Keep projected income out of Ready to Assign.

**Open** — Decide how to suggest reallocations when a category runs short or there is too little money to fund every target.

**Release check** — A household can have enough money overall while one account runs short before payday. Show when and why. Simulating a large purchase changes the projection without writing to the live budget.

[Budgeting](product-decisions.md#2026-12-18--budgeting) · [Financial goals](product-decisions.md#2026-12-19--financial-goals) · [Reports](product-decisions.md#2026-12-19--reports-and-analytics) · [Financial planning](product-decisions.md#2026-12-19--financial-planning)

## 5. Agent assistance

Start with one responsibility that survives a chat session. **Follow an expected refund until it arrives or needs attention.** Use the existing job queue to resume checks, retain evidence and stop once resolved. This can start after privacy controls and payment tracking are in place.

- Learn preferences silently from corrections. Require approval for explicit rules. Turn a receipt into a suggested category split whose amounts sum to the original purchase. Apply only after approval. Keep one bank entry and one statement match.
- On salary arrival, prepare an editable monthly draft using commitments, goals, spending and past reallocations. Explain recurring shortfalls separately from one-off expenses. Ask before applying changes.
- Produce monthly and annual reviews linked to evidence. Flag stale sources. Store the source and date of remembered preferences and recompute financial totals from current records.

**Release check** — Replay a late refund, duplicate alert, sync outage, one-off category correction and multi-category receipt. Check both the proposed outcome and when the agent should stay silent. Verify that restricted information never reaches a disallowed provider.

## 6. Limited automation

Let users describe complex rules in plain language. Preview historical matches and show exact conditions, actions and limits before approval. Execute approved rules deterministically.

Owners and editors may delegate only actions they can perform. Recheck permissions and limits at execution time. Record the trigger, authorization and result. Let users inspect, edit, pause, revoke or delete rules. A global pause stops automated writes while leaving monitoring active.

**Release check** — For a rule capped at ₹2,000 per month, two ₹1,500 requests cannot both run automatically. A retry cannot repeat a move. Revoked permissions or a global pause prevent queued changes. An authorized user can inspect and reverse the operation.

[Automation decisions](product-decisions.md#2026-12-19--automation)

## Later — Investment connectors

Revisit investments with Zerodha and INDmoney MCP connector work. Import all available history, including sold holdings. Verify actual coverage and disclose gaps. Revisit consolidated INR reporting, USD values, fund overlap, performance, watchlists, research and news then. Investment recommendations remain deferred.

[Investment decisions](product-decisions.md#2026-12-18--investments)

## How this fits the existing queue

[goals.md](../goals.md) drives autopilot. This roadmap does not change what it runs.

- **G1 and G3.** Check revocation behavior against `c6319070` on the invariants branch. Reuse the metrics work already on `dev` in `7225dc9f`.
- **G4 and G5.** Start evaluation cases with milestone 1's calculations. Add multi-step outcomes, permission changes and retry tests before enabling automated actions.
- **G2 and G6.** Prompt caching is a separate optimization. Exposing Pennywise as an MCP server is independent of connecting to brokers.
- **U1–U6.** Verify remaining refactors against merged work before scheduling them. Avoid repeating completed cleanup.
