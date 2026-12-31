# Pennywise product decisions

This log records product direction. It does not imply a feature has shipped. See the [product roadmap](roadmap.md) for delivery order. When a decision changes, date the revision and preserve the reason.

## 2026-12-18 — Shared finances

Build the financial features people need before adding agent automation. Start with two partners managing their financial lives in one shared budget.

### Agreed

| Area | Decision |
| --- | --- |
| Budget | Keep the existing budget as the boundary for accounts, transactions and access. Both partners can see the whole budget. Existing roles still govern editing. |
| Ownership | Accounts, assets and liabilities can have one or more owners. Record who owns them without assigning percentages. Ownership grants no additional permissions. |
| Reporting | Show individual and joint holdings separately. Count each joint holding once in household totals. |
| Spending | Record who paid separately from the funding account and whoever entered or edited the transaction. |
| Categories | Share categories and allocations across the budget. No per-person category targets, splitting expenses between people or automatic debts between partners. |
| History | Members should be able to see who changed a transaction or a monthly category allocation, when it changed, and the old and new values. |

**2026-12-21 — Member linking.** The owner can reserve an unlinked person for an invitation. Link only on acceptance. Never guess from a name or email. Keep the link when someone leaves or is removed so rejoining preserves their history. An owner can replace an existing member’s automatic profile only if it has no ownership or transaction history.

**Grocery example.** Both partners share a ₹1,000 grocery allocation. In one month they pay ₹600 and ₹400. The next month they pay ₹100 and ₹900. Both months show ₹1,000 spent and ₹0 remaining. Only the payer breakdown changes. If one partner edits the other's purchase, the history identifies the editor and the payer stays the same.

### Agreed on 20 December 2026

- Represent people separately from budget membership, with an optional login link. Preserve attribution when someone leaves.
- Preselect the budget owner for unconfigured accounts. Wait for confirmation before assigning any historical payments. Attribute previously unassigned history only for accounts confirmed with a sole owner. Historical joint payments stay unknown.
- Default new payments and income to the sole owner, joint for multiple owners and unknown for no owner. Store the result on the transaction. Later ownership changes leave history alone. Allow corrections to a person, joint or unknown.
- Keep an append-only, budget-scoped audit log. Capture changes in the same database transaction using PostgreSQL triggers and actor information supplied by the application.
- Distinguish human, system and agent changes. Record the source, initiating user when applicable, and an operation ID for related changes. Explicitly allowlist fields to exclude secrets and raw bank messages.
- Offer history on each entity and a budget-wide activity feed. See the December 19 decision on operation-level undo.

### Open questions

- Which changes beyond transactions and allocations should appear in the first audit release? Who can view history after access or ownership changes?

### Deferred

Separate personal budgets, private accounts within a shared budget, cross-budget transfers and a household layer can wait. If partners separate finances later, retain historical ownership and payer information. The migration approach remains open.

## 2026-12-18 — Accounts

### Agreed — Account tracking

- Use transaction balances for bank accounts, cash and credit cards.
- Use dated valuations for assets such as investments, property, gold and vehicles. Record contributions and withdrawals separately so reports can distinguish money moved from changes in value.
- Preserve valuation history for net worth reports. A change in value alone affects neither cash income nor spending nor the amount available to assign.
- Start with manual valuations. Broker integrations can supply values later.

### Open question — Adding a loan already in progress

The current report assumes a scheduled payment in each month after the start month and before the first recorded payment. With no payments recorded, it continues making this assumption through the report period.

Should setup capture the first EMI due date and let the user confirm earlier payments or supply the lender's outstanding principal as of a specific date? Keep estimated payments distinct from confirmed ones.

**Direction on 22 December 2026** — Calculate a loan from the first date it was payable, applying each interest rate from its own effective date. Use the lender's outstanding principal to verify the result.

### Reported gaps — Loan payments and rate changes

- The bank deducts one combined EMI for two loans. The email import captures that debit, but the full amount currently goes against one loan balance.
- A lender can change the rate during a loan. Pennywise stores one rate per loan and uses it for the entire calculation, so overwriting it can change historical balances.

### Agreed — Linked loans with one recurring payment

- Link the loans paid through a single debit. The user sets a recurring rupee amount for each loan once. Reuse those amounts when the combined payment matches their sum.
- Keep one bank transaction and count it once against the shared payment category. Track each loan's balance separately, applying its portion to interest and principal under its own terms.

### Agreed — Loan changes, reconciliation and closure

- If the debit differs from the configured total, ask the user to review the allocation. Let them correct one payment or change future amounts without duplicating the bank debit.
- Record the effective date of each rate or EMI change. Show the rate in effect today and preserve earlier terms for historical calculations.
- Check each corrected balance against the lender's outstanding principal on the same date.
- Support prepayments and record whether they reduce the remaining term or the EMI.
- Record final settlement details when closing a loan.

**Agreed on 22 December 2026**

- A prepayment reduces interest from the day it was paid. Treat an unmarked extra payment as before: same EMI, shorter term. Suggest marking it, but never mark it automatically.
- Let a loan be settled even if the lender's figure differs from Pennywise's balance. Show the difference first and keep it on the settlement record.
- Keep settled loans readable in a collapsed group under Loans.

## 2026-12-18 — Transactions

### Agreed — Receipt-based category splits

Keep one category by default. When the user provides a receipt, the agent reads the items, groups them by budget category and suggests the amounts. Let the user accept the suggestion or keep the original category. The transaction editor has a **Split** option too, so a payment can be split without a receipt; there is no separate split form. (Changed 23 December 2026. Before, only a receipt could split a payment.)

Only apply a split after approval and when the amounts add up to the bank transaction. Keep one payer, one account entry and one statement match. Count only the allocated amounts in category totals. When money comes back for a split payment, a full refund (within a rupee) gets the same split and an amount equal to exactly one part gets that part's category. For any other amount, ask.

A receipt can be attached to an existing payment, or added on its own from **Upload bill** (see below). A local model reads the photo by default, because names and numbers can't be masked in a picture. The AI privacy settings can allow a cloud model to read it.

Reading starts when the user asks, not when a file is attached, since not every attachment is a receipt. Everything attached to the payment is read together, as pages of one receipt. When the amounts don't agree, show what was read and why, and suggest nothing. Someone who can't open an attachment isn't shown what was read from it, and deleting it deletes the reading.

**Example.** A ₹2,000 supermarket debit covers ₹1,500 of groceries and ₹500 of household supplies. The household spent ₹2,000 in total.

### Agreed — Adding a bill on its own

(23 December 2026. Before, a receipt could only be added to an existing transaction.) On web the user uploads a bill; on Android they scan or upload it. They choose the account it was paid from, and Pennywise reads the bill in the background.

- Add the transaction straight away, waiting for approval, with the shop, date, amount, category or split, and the bill attached.
- If exactly one payment has the same account and amount within two days, attach the bill to it instead. Keep the bank's amount, date and category, say which payment it was, and offer **Not this payment**. If several could match, ask.
- If something can't be read, show what was and let the user finish it. If the items don't add up to the total, let the user check the amount and finish it too, unless an existing payment has exactly that total: a misread total looks just as clear as a right one.
- When the bank's message comes after the bill, Review offers **Same payment** instead of making a second transaction.

### Agreed — Expected refunds

Let users mark a purchase as awaiting a refund. Track the expected amount and monitor incoming credits until receipt is confirmed.

### Proposed — Matching refunds and reversals

Suggest a link between a posted credit and the original purchase. Keep both entries on their actual dates, support partial refunds and show the amount refunded and the net cost. Suggest the original category when the match is clear.

### Agreed — Reimbursements

Reuse expected payment tracking when a user pays an expense on behalf of someone else. Record who owes the reimbursement, how much to expect and an optional due date. Keep this optional and never infer a debt from a shared household expense.

Show outstanding reimbursements, refunds and money lent together in a “Money owed to me” view. Suggest matches for incoming credits and remind the user when a repayment is overdue.

### Recurring and scheduled transactions

**Current workflow.** The user relies entirely on bank email ingestion for transaction entry.

**Agreed.** Ask for approval before tracking each newly detected recurring pattern, even when confidence is high. Once approved, monitor subsequent occurrences without asking each time.

**Proposal.** Show upcoming amounts and dates in forecasts without changing account balances. Match each occurrence to its imported transaction, including transactions that arrive early. Flag significant differences or missing matches for review. A missing email alone cannot establish that a payment was missed.

Keep automatic transaction creation available separately for users who explicitly choose it.

### Agreed — Learning from transaction corrections

Learn preferences silently from corrections and use them to inform future predictions. Suggest explicit rules for recurring patterns and require approval before activating a rule. A single correction can be an exception.

## 2026-12-18 — Budgeting

### Agreed — Learn from mid-month budget changes

The user auto-assigns targets, distributes the remaining income manually based on expected expenses, then moves money between categories as needs change. The agent should learn from those adjustments as well as actual spending.

### Agreed — Record and explain category moves

- Preserve the initial allocation and subsequent changes. Distinguish automatic funding, manual assignments, moves between categories and covering overspending.
- Save both sides of a move together so either both succeed or neither does. Record the source, destination, amount, budget month, time and actor in the audit history. Include moves involving Ready to Assign.
- Look for repeated shortfalls and categories that regularly supply funds. Compare moves with actual spending and upcoming commitments before suggesting changes. An isolated expense does not establish a new monthly target.
- When salary arrives, suggest a monthly allocation based on targets, spending, previous adjustments and upcoming commitments. Let the user edit and approve the draft before applying it. Keep target changes separate from one-month adjustments.

### Skipped — Reusable monthly plans

Skip manually maintained monthly allocation templates. Use existing targets and the editable monthly draft.

### Proposed — Covering overspending

When a category goes negative, suggest where to cover the shortfall based on past moves, remaining funds and upcoming commitments. Show how much would remain in the source category. Let the user approve, change or dismiss the suggestion.

### Agreed — Month-end overspending review

Prompt the user to review overspent categories at month-end. If they skip the review or cover only part of a shortfall, carry the remaining negative balance into the same category next month. Do not also deduct it from Ready to Assign.

### Proposed — Funding targets when money is limited

When the total needed for targets exceeds the amount ready to assign, preview a plan that stays within available funds. Show which categories would receive money and which would remain short. Let the user adjust and approve the plan before applying it.

### Agreed — Future-month planning

Let users preview several months ahead using income history, recurring commitments, targets, spending patterns and planned one-off expenses. Distinguish money already assigned from amounts that still depend on expected income. A preview leaves Ready to Assign unchanged. When income arrives, refresh the draft using actual funds, existing assignments and any unresolved overspending before asking for approval.

### Agreed — Account balance forecasts and idle cash

Project the balance of each payment account by date. Warn when upcoming payments could leave an account short before the next deposit, even if the household has enough money overall. Show the date, amount and transactions behind the warning. Replace expected payments with matched imports to avoid counting them twice.

Offer 30-, 60- and 90-day views, configurable minimum balances and suggested transfers. Identify cash that appears idle after accounting for upcoming commitments, reserved funds and minimum balances. Explain the estimate and leave any action to the user.

## 2026-12-18 — Bills and subscriptions

**Current workflow.** Most bills arrive by email.

### Proposed — Variable bills

Start with email. Route bill notices and reminders to bill tracking without posting a transaction. Repeated reminders should update the same bill for that billing period.

Reuse approved recurring patterns. Forecast an estimated amount until a bill arrives. Use the billed amount and due date to update that occurrence, then match the actual payment. Keep the estimate, bill and payment linked so the same expense is counted once. Flag an unmatched bill for review rather than assuming it went unpaid.

### Agreed — Subscriptions

Show subscriptions through a filter on recurring expenses. Skip a separate subscription manager.

### Agreed — Notification channels

Use Android push notifications and an in-app notification centre for payment alerts. Skip email and daily briefings for now.

### Proposed — Payment reminders and monitoring

Remind the user before a manual payment is due. For automatic payments, alert them if the payment account might run short or the expected debit remains unconfirmed after the due date. Stop reminders when the payment matches or the user confirms it. A missing email alone does not prove payment failed.

## 2026-12-18 — Debt management

**Current workflow.** The user pays the full credit card statement balance each month.

### Proposed — Credit card statement payments

Track the original statement total, due date, confirmed payments and remaining statement amount separately from new purchases. Match payments to the statement without counting both sides of a transfer. Update reminders after partial payments and stop them once the statement is settled.

### Agreed — Credit card EMI conversion tracking

Link the original card purchase, its conversion credit and subsequent installments so spending is counted once. Keep the posted entries available for statement reconciliation. A confirmed conversion credit offsets the purchase, even when the merchant names differ.

**Proposed matching behavior.** Ask for review if a credit is missing or could be a refund. Never invent a credit or restore a deleted transaction automatically. Match imported installments against manual entries. Preserve funds assigned upfront and show the remaining commitment separately from posted spending.

## 2026-12-18 — Investments

**2026-12-19 — Deferred until MCP connector implementation.** Revisit portfolio features, watchlists, research and news monitoring when implementing the Zerodha and INDmoney connectors. Keep the agreed full-history import requirement for that work.

### Proposed — Consolidated holdings

Show individual holdings across investment accounts in one portfolio. Retain the account, owner and last update for each position. Combine the same security across accounts for the household view and allow drilling down to each account. Count each investment once in net worth, even when both an account valuation and its holdings are available.

### 2026-12-19 — Portfolio coverage

**Current workflow.** Zerodha for Indian stocks and mutual funds, INDmoney for US stocks.

**Proposal.** Show the household portfolio total in INR. Keep US holdings in USD alongside their INR equivalent, with the exchange rate and valuation date visible. Distinguish changes in the USD price from changes in the exchange rate.

**Agreed — Investment history.** Import the full transaction history available from each platform, including earlier investments that have since been sold.

### Proposed — Asset allocation

Show where the portfolio is invested across asset classes, markets and individual companies. Where dated fund holdings are available, combine direct and indirect exposure without counting the fund twice. Show any unclassified portion separately.

**Current workflow.** Investment decisions are based on opportunities and conviction. No fixed allocation target is assumed.

**Deferred.** Revisit agent-generated investment suggestions later, including recommendations about rebalancing or where to invest new funds.

### Deferred — Watchlists and research

Keep a single watchlist across Indian and US markets. Let the user record why a company is interesting and what to check next. Surface dated, source-linked updates relevant to those questions.

## 2026-12-19 — Financial goals

### Agreed — Derive category targets from financial goals

Start with a measurable outcome, such as covering six months of expenses or paying off a loan by the end of its tenth year. Use that outcome to derive one or more category targets. Track progress in terms of the original goal, such as months covered or projected payoff date.

### Proposed — Calculating targets

- Emergency fund. Multiply the monthly expense baseline by the desired months of coverage. Subtract existing reserves. A separate funding deadline lets Pennywise suggest a monthly contribution.
- Loan payoff. Compare the projected payoff date with the deadline. If needed, suggest an extra payment target after accounting for the scheduled EMI. Recalculate when loan terms change.
- Show suggested changes for approval. Reuse existing category targets where possible to avoid budgeting for the same goal twice.

### Agreed — Clarify preferences during goal setup

When a choice materially affects the target, the agent asks during setup and saves the answer with that goal. For an emergency fund, it can show the estimated amounts for usual spending and essentials, then let the user choose which expenses to cover. Skip the question if the user has already specified the scope.

### Proposed — Progress across categories

Use existing category targets for objectives that fit a single category. For a goal spanning several categories, show combined progress without reserving the same money twice. For example, a trip could include flights, accommodation and daily expenses. Distinguish money already spent on the goal from money still available for it.

## 2026-12-19 — Reconciliation and financial invariants

### Agreed — Verify account balances at statement close

Build checkpoints into the existing Reconcile view and statement import workflow.

Show transaction matching and closing balance verification separately. Compare the statement's closing balance with the account's posted balance at the same cutoff. Explain timing differences and show any remaining discrepancy. If the closing balance is unavailable, leave it unverified.

Save the last verified date and balance for each account. Recheck affected periods when earlier transactions change. Suggest causes for review before making any correction.

### Agreed — Transfer integrity

For a transfer between two accounts in the same currency, check that both entries exist, link back to each other and have equal and opposite amounts. Track whether each side has independent confirmation from a bank alert or statement. A generated counterpart alone does not confirm that the receiving bank posted the credit. Flag likely duplicate imports for review.

When the ledger exactly matches a statement's closing balance, automatically confirm pending transfer entries included in that account's balance through the statement cutoff. Label these entries “Confirmed by reconciliation” so the source is clear. An exact total can hide offsetting errors. Keep duplicate and broken-link checks active.

Derive this confirmation from valid checkpoints. If a checkpoint becomes invalid, return an entry to pending unless another valid checkpoint, direct evidence or manual confirmation still covers it. Each account is assessed separately.

### Agreed — Derive category balances

Remove the need to update stored carryovers on every write. Derive available balances from assignments and eligible transaction activity through the selected month, including refunds and negative carryovers. Use audit history to explain changes. Current balances must remain computable for periods before audit logging began.

**Existing work as of 2026-12-19.** Commit `2fd1d758` on `origin/fix/invariants` drops `monthly_budgets.carryover_balance` and derives running totals in SQL. This work is still separate from `dev`.

### Agreed — Speed up reads with budget checkpoints

Measure the derived queries first. If needed, save rebuildable month-end snapshots of each category and Ready to Assign. Start at the latest valid snapshot and sum subsequent activity. A bank statement checkpoint verifies an account total but cannot reconstruct the category breakdown.

Invalidate affected snapshots from the earliest changed month when historical records change. For example, moving an October purchase from Dining to Groceries changes both categories from October onward even though the bank balance stays the same. Fall back to an earlier valid snapshot or the full calculation.

### Proposed — Budget and accounting invariants

For each month, check that category balances including Ready to Assign sum to the net balance of on-budget accounts at the same cutoff. Check that category-to-category moves preserve the total assigned and leave Ready to Assign unchanged. Exclude projected income from available funds.

Check affected records on writes and run a periodic read-only audit for older discrepancies. Distinguish valid overspending from a calculation error. Show the evidence before any repair.

## 2026-12-19 — Audit and history

### Agreed — One shared history table

Use one `audit_operations` row per logical action and one shared `audit_history` table for all entity types. Link each change to its operation within the same budget. This lets the app retrieve everything affected by a move or bulk edit in one query. Commit the live changes, operation and history together.

Undo creates a new operation whose `reverses_operation_id` points to the original. Apply the inverse changes to the live records and append their history under the new operation. Keep the original rows intact.

### Agreed — Field-level changes

Keep business intent on `audit_operations`. Each `audit_history` row identifies the entity, its version and the action (`CREATE`, `UPDATE` or `DELETE`). Its `changes` JSONB object contains only changed, allowlisted fields. This keeps the same format across entities and lets undo distinguish an unrelated edit from a conflicting one.

Use `set` with `from` and `to` for replacements, `increment` with `delta` and `result` for relative changes, and `add` or `remove` for collection items. The operation determines the meaning of a write. Moving money changes an assignment by a delta. Entering a new total sets it to an absolute value.

For a ₹1,500 move from Dining to Groceries, record −₹1,500 and +₹1,500 against the two monthly assignments. Include the resulting assigned amount on each row so the UI can show the previous amount by subtracting the signed change. Undo applies the opposite amounts to the current assignments, preserving compatible later edits. Recheck both sides together and prevent a second undo of the same operation.

For a transaction recategorization, record the previous and selected category IDs. If someone has since changed the category again, flag the conflict before writing anything.

### Agreed — Hexagonal architecture

Keep audit and undo behind the existing service and repository boundaries. Go owns permissions, attribution, operation intent, conflict detection and reversal rules. Services use driver-independent ports. The storage adapter must commit the financial writes and their audit history together.

### Agreed — Capture and reversal

Define an `AuditedTxn` port in `shared/ports/repository` and a separate port for reading history. Wire them through `shared/factory`. The PostgreSQL adapter can reuse `DBTxn.Do`, record the operation and bind its ID to the transaction. Nested repository calls join the same operation. Keep pgx, transaction-local settings, JSONB and trigger functions inside the adapter and its migrations.

Go supplies the change semantics for each operation, including reversals. Triggers capture the actual field values, including indirect changes such as a payee merge updating many transactions. Cover every writer before enforcing a matching operation on audited writes, including imports, scheduled jobs and maintenance. Test the port contract against PostgreSQL with a bulk update, a wrong-budget operation and a failure halfway through a move. Migration 44 records unlabelled changes to tracked transaction and assignment fields under a system operation per budget and database transaction. Never infer an actor from budget ownership.

Start with one move endpoint for web and Android. The service validates access and uses the audited transaction to lock affected assignments in a consistent order and apply both changes. PostgreSQL triggers compare allowlisted fields on the rows actually written and append history under the matching budget and operation. Treat a first assignment during a move as a change from zero. Skip unchanged values. Roll back the whole operation if either write or its history fails.

Undo loads the operation by budget and ID, locks the affected records and checks later revisions against the preview. Apply validated inverses through the relevant service methods, including lifecycle rules for creation and deletion. Use a unique, budget-scoped reversal link to prevent concurrent duplicate undos. The same triggers capture the reversal.

### Agreed — Undo from activity history

Show each user action as one entry, including both sides of a category move or every transaction in a bulk edit. Let members inspect the individual changes.

Preview the effect of undoing an action. Check current permissions and flag conflicts with later edits before applying a reversal. Reverse a category move as a unit. Record the reversal as a new event linked to the original so both remain visible.

Defer restoring an entire budget to a previous point in time.

## 2026-12-19 — Reports and analytics

### Agreed — Original plan versus actual spending

Preserve the initial monthly plan so later reallocations do not hide which categories consistently needed more or less money. Show opening carryover, initial assignments, subsequent changes, final assignments and actual spending. Let users inspect the moves and transactions behind a difference.

Automatically save the month's original plan the first time funding allocations bring Ready to Assign to zero. An empty month starting at zero does not trigger a snapshot. Later moves leave the original intact. Allow the user to set or replace the snapshot manually.

### Agreed — Financial health indicators

Show savings rate, emergency fund coverage in months, debt payments as a share of income, fixed commitments as a share of income, available liquid cash, annual net worth growth and the number of financial goals on track. Use the expenses selected for the emergency fund goal. Show trends and let users inspect the calculation and inputs behind each figure. Skip a composite score.

### Agreed — Household and individual reports

Default to the whole household. Filter existing reports by who paid an expense, who earned or received income, and who owns an asset or liability. Keep joint holdings separate from individual holdings. Skip a separate partner comparison report.

Default to a sole account owner where appropriate and allow manual overrides. A salary deposited into a joint account can still belong to one earner. Include unattributed transactions in household totals and label them clearly.

### Agreed — Agent-generated financial reviews

Generate monthly and annual reviews only. At month-end, highlight material differences from the original plan, progress toward goals and decisions for next month. Annually, summarize longer-term trends and revisit goals. Link each finding to the underlying records. Let users approve or dismiss proposed changes before they affect the next budget.

## 2026-12-19 — Automation

### Agreed — Rules in plain language

Keep the manual rules interface simple. Let the agent turn complex instructions into structured rules. Show the exact conditions and actions, preview matches against past transactions and require approval before enabling the rule for future imports. Run approved rules deterministically. Keep them visible and editable alongside manual rules.

### Agreed — Event-driven actions and limited execution

An event can trigger a notification, prepare a draft for review or run a previously approved rule. Budget reallocations require review by default. Users may explicitly authorize a specific action within defined limits. Ask for approval outside those limits. Record each automated change in the audit history.

### Agreed — Automation management

Show active and paused rules in one place. For each rule, show what triggers it, who approved it, its limits and recent outcomes. Let users pause, edit or delete a rule, revoke permission or pause all automatic changes while keeping monitoring and suggestions active. Link automated changes to the triggering event, rule and authorization.

## 2026-12-19 — Privacy and security

### Agreed — Data sent to external models

Make privacy levels configurable by model and task. The cloud default permits exact amounts when needed, with identifying information removed or replaced by aliases. Offer stricter options for aggregates only or no financial amounts.

Apply the privacy filter before data leaves Pennywise. For spending questions, calculate totals internally and send only the fields needed for the answer. Exclude raw notes by default. Never send account numbers, credentials or tokens in model context. Apply the same rules to conversation history, memory, tool results and external traces.

### Agreed — Agent permissions in a shared budget

Owners and editors can authorize standing rules for actions they can already perform manually. The owner can review all authorizations. Limit interactive actions to the requesting member's current budget permissions. For background actions, verify the authorizing member's current access and the rule's limits at execution time. Pause the rule if authorization is lost.

### Agreed — Retention of source material

Retain imported bank emails and original statement files indefinitely. Do not automatically expire them after processing or reconciliation.

### Decided while building, 22 December 2026 — Model privacy settings

These are defaults chosen during the build. Change any that turn out wrong.

- Settings belong to a model, in Settings → AI. There are four tasks: the assistant, reading messages, choosing categories and reading statements.
- Reading messages and statements offers only exact amounts or not using the model, since the model can't read an amount it isn't shown. Choosing categories also offers no amounts. The assistant also offers totals only.
- Account and card numbers, phone numbers, email addresses, PANs and payment addresses with numbers in them become aliases such as "account 1 ending 6789". Pennywise turns them back before anyone sees the answer. The last four digits stay, because matching an account needs them. Bank payment references and names stay.
- One-time codes, CVVs, PINs and passwords are removed, not replaced by an alias. A short number near one of those words counts as a code unless it's an amount, a year or an account ending.
- With totals only, the assistant can't read single transactions, run its own queries or see amounts from earlier answers. It still sees the amounts in the question.
- Notes are left out unless the owner allows them for the assistant.
- A model that isn't allowed a task is passed over for the next one in line.

### Decided while building, 22 December 2026 — When a member leaves

Access ends at once. Their mailboxes are disconnected from the budget and their open invitations are revoked. Transactions, history and the emails already imported stay, still attributed to them. Original documents they shared are private again. Rejoining restores the same identity, and they connect their mailbox again themselves.

### Decided while building, 22 December 2026 — Money expected back

- A refund belongs to a purchase and can't be more than it cost. Reimbursements and money lent can also stand on their own.
- A credit settles one expected payment. It's suggested when the payer and the remaining amount agree, and matched only when someone confirms.
- A matched refund goes back to the purchase's category unless the person unticks that. For reimbursements the box starts unticked.
- Pennywise never works out debts between partners from who paid.

### Decided while building, 22 December 2026 — Following money expected back

- Plain code follows it. No AI model is involved, so nothing about it goes to one.
- A credit is asked about when it's from the same payer and between half and 110% of what's left. Smaller ones are usually cashback. The right amount from someone else is only mentioned once the payment is late.
- "Not this one" and Unlink are remembered for that credit. It can still be picked under Find the payment.
- A refund with no due date is raised once after 14 days of silence. Money lent and reimbursements without a due date never are.
- While email sync is down, the text says so and doesn't suggest chasing anyone.
- Each credit, due date and silence is raised once. It stops when the money is matched or no longer expected.

### Decided while building, 22 December 2026 — Upcoming bills

- A recurring rule either adds the transaction itself or waits for the bank's. Waiting suits anything whose alerts already reach Pennywise, and is what a suggested pattern uses.
- An estimate is the average of the last three payments, or the rule's amount. The bill's own amount and date replace it.
- A bill email goes to the bill from the same biller due within 12 days. It never reopens a paid one. A bill that doesn't state an amount and a due date is ignored, and so is one from a sender that can't be verified.
- A debit settles a bill by itself when the payee and billed amount agree, or when it's within 25% of an estimate for the same payee. Anything else is suggested. A payment someone unlinks isn't matched to that bill again.
- Past due without a payment reads "not seen yet", never unpaid.
- A pattern is suggested after three monthly payments that stay within twice each other. "Don't ask again" is permanent for that payee.

### Agreed, 24 December 2026 — Bills read from email

This replaces the rule above that a bill without a stated amount and due date is ignored.

- A bill with a PDF stays hidden until the PDF is read, then the user is told. The PDF's amount wins over the email's.
- A bill that can't be read waits at the top of Upcoming bills with the reason and a short form. A locked PDF just says so.
- The connection or account number keeps two connections from one company apart. When it's missing and the amount differs, ask.
- A bank's notice of an automatic payment is added directly when it states an amount and a date. Only that payment is added, not later months. Cancelled ones and confirmations of a payment already made are ignored.
- A failed automatic payment is shown at the top as "didn't go through".
- An emailed receipt is only labelled for now.

### Decided while building, 22 December 2026 — Card statement payments

- Only a card's newest statement is tracked. An older unpaid one is already part of its balance.
- Transfers into the card after the statement date count as payments, and so does a credit of exactly the total. Other credits are refunds and don't reduce what's due.
- A reminder email about a card statement isn't added as a second bill.

### Decided while building, 22 December 2026 — Card EMI conversions

- Until a conversion credit is confirmed, the purchase stays the spending and instalments on a statement are left out. Once confirmed, the credit cancels the purchase and the instalments count.
- A credit is only suggested, never linked automatically, because one of the same amount can be a refund. Confirming it offers to use the purchase's category so the two cancel there too.
- Instalments link by card, amount and month. Each month takes one, and an entry someone unlinks isn't matched again.
- Funds assigned upfront are not moved. The remaining commitment is shown under Upcoming bills.

### Decided while building, 22 December 2026 — Sync status

- Each mailbox is checked once a day as well as on Gmail's push, so "last checked" is never more than a day old while sync works. Two days without a check count as an outage.
- Reports and Upcoming bills say from which date transactions may be missing. Every member sees that; only the connecting member sees which mailbox.
- Reconnecting, retrying and importing past emails can overlap. The same message is never imported twice.
- Mail skipped during a pause stays skipped after resuming. Import past emails brings it in, and the note about missing transactions ends when the mailbox resumes.

### Decided while building, 22 December 2026 — Reminders

- A manual payment and a card statement are announced 3 days ahead. An automatic payment is announced only if its account can't cover the automatic payments due in those 3 days.
- A payment not seen by the second day after its due date reads "not seen", never unpaid. If email sync is down, the reminder says so.
- A reminder goes away by itself when the payment matches or someone confirms it. Changing the amount rewords it without a second push.
- Each reminder is pushed once, between 8:00 and 21:00 India time. Three or more at once arrive as one push. Reminders have their own Android channel, so they can be muted separately.
- No emails and no daily briefing.

### Decided while building, 22 December 2026 — Month review

- Overspending stays in the category's running balance. Ready to Assign never pays for it as well, so a skipped review carries the deficit exactly once.
- A suggested cover comes from Ready to Assign if it's enough, else from the category that covered this one most often, else from the one with the most to spare. Open bills in the source category are held back first.
- A cover is recorded in the month that was overspent, so the review and the balance now both change.
- The reminder to review shows for the first 10 days of a month, until someone finishes it or nothing is below zero.
- If no original plan was saved, spending is compared with the final assignments, and the page says so.

### Decided while building, 22 December 2026 — Forecasts

- A forecast counts open bills, card statements, recurring rules, loan EMIs, card EMIs, money owed with a date, and payees that have paid in every month for three months. Patterns nobody has approved are named but not counted.
- Card spending leaves the bank account when its statement is due, not when it's spent. A payment with no known account is counted on the main one and says so.
- A payment up to 10 days late counts as leaving today. Older ones are left out with a note. Overdue money owed isn't counted at all.
- Day-to-day spending is off by default, as a separate choice with the daily amount shown, so a warning only names real payments.
- A suggested transfer never takes the other account below its own minimum. One account has to cover all of it.
- Idle cash is what every account keeps above its minimum throughout, less money set aside in categories, shortfalls elsewhere and cards with no due date.
- In the months ahead, a category asks once: for its target, its expected payments or its usual spending, whichever is most. A savings balance with no deadline asks for nothing.

### Decided while building, 22 December 2026 — Goals

- An emergency fund covers either usual spending or chosen essentials, averaged over the last three months. Loan EMIs are always included, once.
- The money for a goal stays in ordinary categories. A category can hold the money of one goal only.
- What those categories already hold counts first. A deadline is optional; without one, no month asks for anything.
- A loan goal asks only for what's needed on top of the EMI. If the loan's own category holds both, its target becomes the EMI plus the extra. Agreed rate and EMI changes are counted.
- Targets are suggested and set only on approval. A suggestion that differs from the current target by up to 5% (emergency fund) or 2% (loan) isn't shown.
- When goals need more than next month's expected income leaves, the page says by how much. It doesn't choose which goal gives way.

### Changed, 29 December 2026 — Goals hold accounts

Replaces "the money for a goal stays in ordinary categories". A category target is what a month should set aside; a goal is a total being built up, wherever the money is.

- A goal can hold several accounts (checking, savings or asset), at their balance or latest value. An account belongs to one goal. Splitting one between goals can come later.
- The amount is typed in. An emergency fund can still be months of expenses.
- Categories are optional: where money for the goal is set aside first. What they hold is added only when every account is outside the budget. An account inside the budget holds the same money its categories stand for.
- Moving money from the goal's category to its account is saving, not spending, and isn't part of usual expenses.
- What goes in each month is the most of its categories' plan and the average moved into its accounts over the last three full months. Moves between its own accounts don't count.
- With an account, the suggested target is an amount each month, because a balance to keep would be moved away.
- Every unfinished savings goal suggests an amount to set aside each month. With a date, it is what the months left need. Without one, it is an equal share of what expected income leaves, in round hundreds, or nothing when none is left. A goal with no category offers to link one, starting with the category its money last came from.
- Money received straight into a category with a savings target ("every month" or "by a date") counts toward the month like an assignment, also after it has moved on to an account. Money back from a goal's own account isn't new, so it doesn't count.
- When this month already has more than its share, the amount is worked out for the months after it, and the target it suggests starts next month.
- Money moved to a tracked asset isn't an expense in "months of expenses" or emergency coverage.
- A goal has an optional description. Agents never see it.

### Decided while building, 22 December 2026 — Financial health

- Shares of income cover the last three full months, so one bonus or one large bill doesn't decide them. The current month is left out until it ends.
- Savings rate is income less spending and debt payments. Card payments aren't debt payments, since the purchases already count.
- Fixed commitments are payees with an active recurring rule, card instalments and debt payments. Past months count from before the rule was added.
- Emergency coverage needs an emergency fund goal. Its trend compares past savings with today's expenses.
- Goals on track has no trend, because past goal states aren't kept.

### Decided while building, 22 December 2026 — What-if scenarios

- A scenario is a list of costs or income, one-off or monthly, each with a date and an account. Only these assumptions are saved, and the comparison always uses today's plan.
- The comparison covers a year of cash in all accounts together, including usual day-to-day spending.
- A one-off cost uses Ready to Assign first, then what goals have saved, starting with the emergency fund. A monthly cost uses what's left in a typical month first, then reduces what goals get.
- New monthly costs count as expenses the emergency fund has to cover.
- Extra income isn't given to goals on its own, so it changes cash and what's left but no goal dates.
- The only thing a scenario can apply is adding a one-off cost to Upcoming bills, one click each. Targets and assignments stay a manual decision.

### Proposed — External integrations and consent

Each member authorizes their own connection and selects the destination budget. Before connecting, show what data will be imported, who can see it and how long it will be retained. Stop future imports into that budget when permission is revoked or the member loses access. Keep existing financial records intact.

### Agreed — Sharing original documents

Financial records imported into a shared budget are visible to its members. The member who connects the account decides whether to share the original bank emails and statements. Original emails are private by default, with a separate setting per mailbox. A separate member setting covers both uploaded and emailed statements in that budget.

## 2026-12-19 — Integrations

### Agreed — Connection health

Show connection and authorization status, failed imports, and the last successful sync separately from the last imported transaction. Alert the connecting member when a connection needs attention. Support manual resync and historical backfill. After recovery, check the missed period for missing records and avoid duplicate imports. Flag reports and forecasts affected by incomplete data.

## 2026-12-19 — Financial planning

### Agreed — What-if scenarios

Let the user describe a possible financial decision and compare it with their current plan. Show editable assumptions and the effect on cash flow, emergency coverage and goal dates. Allow saving a scenario and revisiting it as circumstances change. Keep the scenario separate from live transactions, allocations and goals. Ask before applying any proposed budget changes. Defer more extensive retirement and financial independence projections.
