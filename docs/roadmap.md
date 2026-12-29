# Pennywise product roadmap

19 December 2026 · Proposed delivery order · Status updated 29 December 2026

**Goal** — Two partners can run one household budget, trust the numbers and delegate routine work to an agent they control.

**Current milestone** — Milestones 2 to 4 are on `dev`. Agent assistance is in progress: following refunds, split payments, bills, learning from corrections and read-only access for outside agents are on `dev` too. See the [handoff log](handoff.md) for what shipped and what's next.

| Order | Milestone | What the household gains |
| --- | --- | --- |
| 1 · Implemented | [Balances and history](#1-balances-and-history) | Explain a balance, verify it against a statement and undo a mistake. |
| 2 · Built | [Shared finances](#2-shared-finances) | Track both partners' money, assets and debt in one budget. |
| 3 · Built | [Payments and imports](#3-payments-and-imports) | See what's due, what's owed and whether the data is current. |
| 4 · Built | [Goals and planning](#4-goals-and-planning) | Turn real goals into monthly targets and test decisions before committing. |
| 5 · In progress | [Agent assistance](#5-agent-assistance) | Get evidence-backed suggestions from receipts, corrections and spending patterns. |
| 6 | [Limited automation](#6-limited-automation) | Delegate repeatable actions within explicit limits and inspect every outcome. |
| Later | [Investment connectors](#later--investment-connectors) | Bring investment history and holdings together when connector work starts. |

The [decision log](product-decisions.md) records the scope of all 15 discussions. The sequence and release checks below are recommendations. Items marked **Open** still need a product decision. The milestones group related work and can overlap where their inputs are ready.

## 1. Balances and history

**Implemented and merged to dev**

1. **Balance verification passed on synthetic data.** The review fixes landed on `fix/invariants` in `d45076c2`. The money integration tests passed. On a disposable database, the migration runner blocked duplicate monthly assignments and preserved both rows. After resolving the conflict, the upgrade from 39 to 42 and rollback and reapplication of 42 passed. The [upgrade test](../backend/shared/adapters/postgres/balance_migration_integration_test.go) compares monthly balances across the upgrade from 39. December stayed unchanged. January's stale ₹500 became ₹400 because a ₹100 purchase had been missed. February carried balances forward without activity. March's uncategorized ₹75 expense reduced Ready to Assign. Category totals including Ready to Assign matched on-budget accounts at each cutoff. No personal data was tested.
2. **History and undo.** Web and Android show one operation for both sides of a move, linked transfers and grouped transaction writes. Owners and editors can preview and reverse moves, transaction creation, edits, location changes, status changes, deletions, bulk approvals and bulk deletions. The web bulk approval action now commits once. A stale preview or conflicting change blocks the entire reversal. Undo changes the ledger. It cannot recall learning jobs that already ran.
3. **Attribution.** History records the authenticated user when known. Web and Android supply a display hint. The API also labels scheduled transactions, ingestion, statement imports, API keys and verified internal calls. Unlabelled writes to tracked transaction and assignment fields appear under System / Database. Payer tracking and audit coverage of unrelated entities remain open.
4. **Original monthly plan.** Budget history compares opening carryover, original and current assignments and net activity. First funding to zero saves a plan. Owners and editors can save a manual revision, including for months with no baseline. Reallocations and undo leave earlier plans intact.
5. **Statement checkpoints.** Reconcile compares the ledger at the printed cutoff with the reported closing balance separately from row matching. Verification requires an exact match. The latest valid date is recomputed on read after ledger changes. An edited statement requires verification again. Missing closing balances stay unverified.
6. **Transfer integrity.** Web and Android transaction details check reciprocal links and equal and opposite amounts. Each side shows its own bank evidence, manual confirmation or coverage by a valid statement checkpoint. Verifying an exact closing balance covers pending entries through that account's cutoff automatically. Coverage is recomputed on read. Manual confirmation applies to one transaction version. Late alerts can attach to a unique linked entry with the same bank reference, account and signed amount within two days.
7. **Reconciliation review.** Web and Android flag unmatched ledger entries that share a signed amount and bank reference within five days or, when reference evidence is missing, a payee, date and signed amount. Review shows both entries even when the closing balance agrees. It also shows postings after cutoff, amount differences and unmatched entries. Suggestions never merge or delete transactions.

Measure read performance before adding rebuildable category snapshots. Bank checkpoints verify account totals. Category snapshots accelerate calculations. Neither replaces the underlying records.

**Release check passed on disposable PostgreSQL** — Move ₹1,500 from Dining to Groceries. A failed second write leaves both categories unchanged. A successful move preserves total assignments and Ready to Assign. Undo restores both sides and leaves a trace. Recategorizing an older purchase updates later category balances without changing the bank balance.

[Reconciliation and invariants](product-decisions.md#2026-12-19--reconciliation-and-financial-invariants) · [Audit and undo](product-decisions.md#2026-12-19--audit-and-history)

## 2. Shared finances

Build on the existing owner, editor and viewer roles. Use the history from milestone 1 for household changes.

- **Account start date (shipped).** New checking, savings and credit card accounts can join on any day. Count the signed opening balance once before that day’s activity. Keep earlier imports in reports and reconciliation. Linking a historical transfer across this boundary preserves the original budget impact.
- **Historical transfer review (shipped).** After adding an account or importing history, review opposite entries in Settings → Sharing. Rank matching bank references first. Let an owner or editor link two existing budget entries or keep them separate. Preserve both IDs, dates, amounts and evidence, remove income and expense categories, and undo both changes together. Never auto-link on amount alone.
- **People and accounts (shipped).** Web and Android show account ownership under Settings → Sharing. Confirming an account for the first time backfills eligible transactions for a sole owner. Transaction details allow payer and recipient corrections with audit history and undo. Categories stay shared.
- **Reports on web and Android (shipped).** Household includes all entries. Choose a person, Joint or Unknown. Income and spending follow saved attribution. Net worth uses current account ownership across the selected period. Investment transfers and loan payments follow the investment or loan account. Joint holdings count once in Household and appear separately in Joint.
- **Member linking (shipped).** Owners can select an existing person in Sharing on web and Android. Acceptance links their login. Leaving removes access and rejoining restores the same identity. Existing members can replace an unused automatic profile.
- **Privacy (built).** Gmail connections, retention and document sharing have shipped. Settings per model and task, masking, totals-only and no-amount modes are on `dev`. Owners and editors connect their own Gmail accounts in Email sync. Retain imported emails and statements indefinitely. The connecting member controls original document sharing. Enforce the same choice in document views, exports and agent access. Apply privacy settings per model and task before external calls, including memory, tools and traces. Default to exact amounts when needed with identifiers masked. Offer aggregate-only and no-amount modes.
- **Assets (built, on `dev`).** Use dated manual valuations for tracked assets. Separate changes in value from deposits, withdrawals and spendable income.
- **Linked loans (built, on `dev`).** Splitting one debit, dated terms from the first day of every loan, mismatch review, one-payment corrections and lender balance checks are done. Prepayments with a shorter term or a lower EMI, unlinking and settlement are on `dev`. Allocate one imported debit across loans using configured rupee amounts. Keep independent principal balances and dated rate and EMI changes. Review mismatches, reconcile with lender balances and handle prepayments, term changes and closure. Allow historical corrections without duplicating the debit.

The loan work can start after milestone 1 without waiting for household reports.

**Release check** — A partner can correct a shared expense without changing who paid it. A private statement stays private. A combined EMI appears once in spending and updates two loan balances. A later rate change leaves earlier months intact.

[Shared finances](product-decisions.md#2026-12-18--shared-finances) · [Accounts and loans](product-decisions.md#2026-12-18--accounts) · [Privacy and security](product-decisions.md#2026-12-19--privacy-and-security)

## 3. Payments and imports

**Built and merged to `dev`.**

Use email as the primary input. Start with a refund that someone marks as expected, then reuse the tracking for reimbursements, money lent and upcoming bills.

- Show sync status, last successful check, last import and failures separately. Support reconnect, retry and historical backfill without duplicate entries. Flag incomplete data in forecasts and reports.
- Add a **Money owed to me** view. Track expected amounts, optional due dates, matching credits and overdue items. Never infer debts between partners.
- **Credit card EMI conversions.** Link the purchase, conversion credit and installments. Preserve statement entries and any money budgeted upfront. Flag missing credits for review.
- Ask once before monitoring a newly detected recurring pattern. Filter subscriptions within recurring expenses. Deliver alerts through Android push and the in-app notification centre.

**Built with defaults, to confirm** — How bill emails replace estimates, how partial credits and card repayments match, and when to remind users about manual payments versus autopay are recorded in the [decision log](product-decisions.md). They keep forecasts separate from posted transactions and distinguish the statement amount due from new purchases.

**Release check** — An expected payment, reminder, bank email and replay of the same import produce one actual payment. A missing email during a sync outage leaves the payment unconfirmed. A purchase and matching EMI conversion credit cancel out. Importing the statement twice counts each posted installment only once.

[Transactions](product-decisions.md#2026-12-18--transactions) · [Bills and subscriptions](product-decisions.md#2026-12-18--bills-and-subscriptions) · [Card debt](product-decisions.md#2026-12-18--debt-management) · [Integrations](product-decisions.md#2026-12-19--integrations)

## 4. Goals and planning

**Built and merged to `dev`.**

Build calculations and editable previews first so the agent can reuse them.

- Derive category targets from outcomes such as six months of expenses or loan payoff by year ten. Ask about meaningful preferences at setup. Count existing savings and scheduled payments once.
- Compare original allocations, money moved, final allocations and actual spending. Offer month-end overspending review. Carry any unresolved deficit into the same category exactly once.
- Show the seven agreed financial health indicators with inputs and trends. Preview future months and 30-, 60- and 90-day account balances. Highlight shortfalls, minimum balances and potentially idle cash after commitments and reserves.
- Save what-if scenarios with editable assumptions. Compare cash flow, emergency coverage and goal dates against the live plan. Keep projected income out of Ready to Assign.

**Built with these defaults, to confirm** — When a category ends short, Month review suggests one cover: Ready to Assign if it's enough, else the category that covered it most often, else the one with the most to spare. When there's too little for every goal, Goals says how much is short and leaves the choice to the household.

**Release check** — A household can have enough money overall while one account runs short before payday. Show when and why. Simulating a large purchase changes the projection without writing to the live budget.

[Budgeting](product-decisions.md#2026-12-18--budgeting) · [Financial goals](product-decisions.md#2026-12-19--financial-goals) · [Reports](product-decisions.md#2026-12-19--reports-and-analytics) · [Financial planning](product-decisions.md#2026-12-19--financial-planning)

## 5. Agent assistance

Start with one responsibility that survives a chat session. **Follow an expected refund until it arrives or needs attention.** Use the existing job queue to resume checks, retain evidence and stop once resolved. This can start after privacy controls and payment tracking are in place. **Built and merged to `dev`.** The hourly reminder run does the checking, without a model.

- **Built and merged to `dev`:** learning from corrections ([memory.md](memory.md)) and receipt splits. The salary-day draft and the written reviews aren't built.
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
