# Handoff log

Updated 22 December 2026, at `6ac9a40e` on `dev`.

Start here when picking up the work. The [roadmap](roadmap.md) sets the order and the [decision log](product-decisions.md) records why. Read the `AGENTS.md` of a directory before changing it. Update this file when something ships: add a dated entry, then correct **Next** and **Open**.

## Current state

- Milestone 1 (balances and history) is done. Milestone 2 (shared finances) is in progress.
- `6ac9a40e` is deployed to the Railway `dev` environment: API, cipher, ingest and web. The latest migration is `00056`.
- The Android update for `6ac9a40e` is on the Expo `preview` channel, runtime `0.2.0`.
- No feature work is in progress. `stash@{0}` in the owner's checkout is labelled as a paused draft of historical transfer review. That feature has since shipped, but nobody has compared the two. Ask before dropping any stash.

## Next

1. **Enter the owner's real loans.** Amount borrowed, disbursal date, first EMI date and every rate change, then compare with the lender's figure under Loans → Check with your lender. Investigate any gap before building more on these numbers.
2. **Rest of linked loans.** Record whether a prepayment shortens the term or lowers the EMI, keep settlement details at closure, and allow unlinking.
3. **Asset valuations.** Dated manual values, kept separate from deposits, withdrawals and spendable income.
4. **Agent privacy controls.** Settings per model and task, identifier masking, and aggregate-only and no-amount modes.

Milestone 3 (payments and imports) follows, starting with expected refunds.

## Open

- What happens to old history and active integrations when a member leaves?
- The Android loan screen is type-checked only. Nobody has confirmed it on a device yet.
- The owner has not yet compared linked loan balances with the lender's figures.

## Log

### 22 December 2026

- **Delete an account**. Edit an account, then Delete account, on web and Android. It lists the transactions, transfers from other accounts, recurring transactions, statements and linked loans that use the account, and refuses to delete while any remain. An account's own setup (opening balance, loan details, statement password, payee rules for transfers to it) doesn't block it and stops applying with it. The row is only marked deleted, because dropping it would cascade into deleted transactions that history still shows. The deletion is recorded in budget history and can't be undone there.
- **Loan history** (migration `00057`). Every loan is calculated from its disbursal date with dated rate and EMI changes, on web and Android. Links now only say which loans share a payment; each share is that loan's EMI on the date. Lender balances can be compared with the calculated ones.
- **Android date picker fix**. In `6ac9a40e` the calendar in the linked loan form opens inside its card.
- **Linked loans** (`6ac9a40e`, migration `00056`). One bank debit is split across two or more loans by configured amounts, on web and Android. Schedules are dated, so a new rate or EMI leaves earlier months alone. A debit that differs from the total is left out of every linked loan until someone reviews it.
- **Duplicate transfer guard** (`05c005e4`). Importing one account's statement could create a second copy of a transfer already recorded in the other account. A statement import, or an entry before the account's budget start date, is now refused when the other account has an opposite amount within three days. The error says to use a regular payee, then link the pair in Settings → Sharing. A genuine second transfer of the same amount in that window is refused too.
- **Data repair on dev.** Three duplicate credits made by that bug were removed. The original entries were kept and relinked, with audit history. The owner confirmed the corrected balance.

### 21 December 2026

- **Historical transfer review** (`69e7c146`, `251b32a2`). A searchable list with multi-select in Settings → Sharing. It never links on amount alone.
- **Account start dates and central balances** (`69e7c146`, migration `00055`).
- **Statements** (`8db3f96a`). Recognizes common bank CSV layouts and preserves statement record links.
- **Sharing and privacy** (`fe7ea09c`, `f16123db`, `895f60b0`, `0ae119b1`). Member linking, Gmail sync for editors, control over original documents, and SMS sync tied to one member and budget.

### 20 December 2026

- **Milestone 1 and household reports** (merged in `87a97e3a`). Budget history with undo, original monthly plans, statement checkpoints, transfer checks, account ownership, payer attribution and person filters.

## How the numbers work

| View | Use it for |
| --- | --- |
| `account_ledger` | Account balances |
| `budget_transactions` | Transactions that count toward the budget |
| `category_flows` | Ready to Assign and category activity |
| `category_balances_by_month` | Monthly available balances |
| `valid_balance_checkpoints` | Statement balances that still match the ledger |
| `loan_terms` | Each loan's rate and EMI by date. The first row comes from `loan_metadata` |
| `loan_groups` | Which loans share a payment, and since when |
| `linked_loan_payments`, `loan_postings` | Each loan's share of a payment |

- An account with a budget start date counts its opening balance once. Earlier transactions stay in history and reports but don't affect the budget. A null start date keeps the old behaviour.
- A linked loan payment stays one transaction, on the loan that receives it. Loan splits are worked out on read, so spending and bank balances never change.
- Loan months before the first recorded payment assume the scheduled amount. After that, a missing or unreviewed payment is never assumed. `payments_from` moves that point, so an old prepayment can be recorded without dropping the EMIs around it. With a first EMI date, interest runs from due date to due date. See `loanSchedule` in `backend/go-pennywise-api/internal/service/report.go`.
- A one-off loan split belongs to one version of the transaction. Editing that transaction drops the split, and each loan's own EMI applies again.

## Working on this

- Tests: `make check`, and `make smoke` for the browser suite on a fresh database. Database tests need `PENNYWISE_TEST_DATABASE_URL`; without it they skip silently. See [backend/shared/AGENTS.md](../backend/shared/AGENTS.md).
- Pushing Android changes to `dev` also means publishing a preview update. Steps are in [android-frontend/AGENTS.md](../android-frontend/AGENTS.md).
- Commit, push or change dev data only when the owner asks. Test data repairs on a local clone first.
- Keep account IDs, bank details and credentials out of this file.
