# Database migrations

Goose SQL files, embedded in `shared/migrations/sql` (`sql.Migrations`) and applied by
`go-pennywise-api/cmd/migrations`. The set is written as if for a brand-new
database: each file creates the final shape of one area, so the schema reads
top to bottom with no ALTER history to replay.

| File | Owns |
|---|---|
| `00001_extensions` | `vector`, `pg_trgm` |
| `00002_auth` | users, OAuth providers, API keys, push tokens |
| `00003_budgets` | budgets, accounts, payees, categories, goals, tags, loans, recurring |
| `00004_transactions` | transactions, documents, document blobs, statement imports |
| `00005_classification` | payee rules, predictions, embeddings (cipher) |
| `00006_pipeline_runs` | email pipeline run history |
| `00007_agent` | chat conversations, runs, memory |
| `00008_views` | `category_balances_by_month` |
| `00009_agent_readonly_rls` | `pennywise_agent_ro` role, grants, row-level security |
| `00010_budget_onboarding` | `budgets.onboarding` (wizard progress) |
| `00011_user_llm_providers` | users' own AI provider keys (encrypted); deliberately not granted to the agent role |
| `00012_api_key_ids` | real `api_keys.key_id` values, non-empty constraint |
| `00013_api_key_allowed_referrers` | renames the legacy `allowed_referers` column |
| `00014_mail_connections` | connected mailboxes for ingest (budgets, sealed credentials, cursor, watch, pause) |
| `00015_jobs` | job queue: `jobs` (also the outbox, with named queues), `job_events` history, `job_schedules` |
| `00016_google_provider_identity_only` | `google_provider_users`: drops the Gmail columns, which moved to `mail_connections` |
| `00017_user_llm_models` | AI models split from keys: `user_llm_models` (chat, decision or embedding; one default per kind; enable and order); drops `model` and `priority` from `user_llm_providers` |
| `00018_budget_pipeline_steps` | a budget's changes to the steps of the system pipelines (`shared/pipeline`), including fallback |
| `00019_transaction_sources` | `transaction_sources` (the emails/statement lines behind a transaction, and who wrote them) and `counterparty_aliases` (`CHANNEL \| MERCHANT` → payee); not granted to the agent role |
| `00020_llm_provider_typesafe` | adds `typesafe` to `llm_provider` (decision models only) |
| `00021_cipher_predictions_follow_deletes` | soft-deletes the cipher predictions of transactions already deleted |
| `00022_inbound_messages` | one row per bank message with its status (`needs_review`, `done`, ...), written when its run reports; backfilled from `pipeline.report` jobs; not granted to the agent role |
| `00023_statement_import_jobs` | `statement_imports.job_id`: the cipher job reading the statement |
| `00024_statement_import_files` | `statement_imports.file_path`: the uploaded PDF's key in the document store |
| `00025_account_statement_passwords` | `account_statement_passwords`: an account's statement PDF password, sealed; not granted to the agent role |
| `00026_budget_members` | `budget_members` (who may open a budget: owner/editor/viewer, and each member's selected budget; backfilled with every owner) and `budget_invites` (by email, 14-day expiry); not granted to the agent role |
| `00027_pipeline_step_enabled` | `budget_pipeline_steps.enabled`: a budget turning off a step its pipeline file marks optional |
| `00028_statement_import_file_paths` | backfills `statement_imports.file_path` for uploads that stored their PDF without recording its key |
| `00029_agent_run_metrics` | `agent_runs` metric columns (stop reason, tokens, cost, prompt version, resolved model, turn and tool-call counts; rolled up from `llm_usage`, no backfill) and `tool_invocations` (a run's tool calls, bounded input/output); not granted to the agent role |
| `00030_llm_usage` | `llm_usage`: one row per model call (agent turns, pipeline steps, embeddings, titles, ...), no prompt or response text; not granted to the agent role |
| `00031_llm_provider_lumo` | adds `lumo` to `llm_provider` (chat only) |
| `00032_pipeline_agent_runs` | adds `pipeline` to `agent_key`; `jobs.agent_run_id`: the agent run a model-calling pipeline job recorded (one per job, retries included) |
| `00033_transaction_version` | `transactions.version`: bumped on every write, the ETag that update and delete check against |
| `00034_llm_model_pricing` | prices a user enters per model (`user_llm_models.price_*_micros`: per call, per million input/output tokens); `llm_usage.model_id` (backfilled by slug, else the key's only model) and `cost_estimated` (the cost came from that price); `llm_call_cost_micros()` turns a price into a cost on insert and on repricing |
| `00035_agent_function_privileges` | takes `set_config` and session advisory locks away from every role but the application's, so agent SQL can't move `app.budget_id` (cipher sets it with `SET LOCAL`); warns instead of failing without a superuser |
| `00036_working_memory_per_user` | `working_memory.user_id`: one document per member, not per budget (existing ones go to the owner) |
| `00037_refresh_sessions` | one row per signed-in device holding a SHA-256 of its refresh token, rotated on every refresh; clears the raw tokens `auth_users.refresh_token_hash` held |
| `00038_statement_import_version` | `statement_imports.version`: bumped on every sections write; an edit writes only if the version it loaded is still current |
| `00039_unique_names_and_transfer_payees` | tag names unique per budget ignoring case and spaces (look-alikes merged into the oldest); one live transfer payee per account. Fails if an account already has two live transfer payees |
| `00040_derived_category_balances` | drops `monthly_budgets.carryover_balance`: `category_flows` and `category_balances_by_month` work balances out from budgeted amounts and transactions (one rule for what counts; Ready to Assign is the inflow row). Merges duplicate month rows, then one row per category and month; month format checked on new rows; a transaction or budgeted amount must use a category of its own budget; one system (inflow) category per budget |
| `00041_recurring_anchor_day` | `recurring_transactions.anchor_day`: monthly and yearly dates are clamped from this day, so a rule on the 31st comes back after February |
| `00042_category_balance_range` | Compute the last month once per budget for the running balances |
| `00043_audit` | Append-only operation history for monthly assignments and transactions |
| `00044_audit_sources` | Location changes and per-budget fallback operations for unlabelled database writes |
| `00045_monthly_plans` | Original monthly assignments and manual revisions |
| `00046_balance_checkpoints` | Statement verification and live validity checks |
| `00047_household` | Budget people, account ownership and transaction attribution |
| `00048_member_linking` | Optional household person on invitations and audited login links |
| `00049_document_access` | Private originals, uploader provenance and audited document sharing |
| `00050_member_mailboxes` | Member mailbox ownership and automatic detachment on loss of write access |
| `00051_sms_origin` | SMS submitting member and installation |
| `00052_document_uploader` | Transaction PDF uploader and privacy |
| `00053_legacy_originals` | Assign unattributed historical statement imports and PDFs to the budget owner |
| `00054_transfer_dismissals` | Remember independent entries until either changes |
| `00055_account_ledger` | Dated budget openings, ledger and checkpoint anchors |
| `00056_linked_loans` | Dated loan terms and payment allocations |
| `00057_loan_history` | Dated terms for every loan, first EMI date, lender balance checks |
| `00058_loan_prepayments` | Prepayments counted from the day they were made, and the EMI each one lowered |
| `00059_loan_settlement` | Links that end on a date, and loan settlements |
| `00060_asset_valuations` | Dated values for tracked assets |
| `00061_llm_privacy` | What each AI model may be sent, by task |
| `00062_expected_payments` | Money expected back, and the credits matched to it |
| `00063_bills` | Tracked recurring payments, and one bill per period |
| `00064_card_dues` | What each card statement asks for, and what has been paid |
| `00065_emi_plans` | Card purchases converted to EMI: the credit and the instalments |
| `00066_alerts` | Reminders about bills, money owed and email sync, and who has read them |
| `00067_month_reviews` | Months whose overspending someone has reviewed |
| `00068_account_minimums` | The least to keep in an account, for forecasts |
| `00069_plan_goals` | Goals, and the categories that hold their money |
| `00070_plan_scenarios` | Saved what-if scenarios |
| `00071_expected_refused` | Credits someone said aren't the money they expect |
| `00072_loan_interest_and_number` | Whether a lender charges interest by calendar month, and loan account numbers |
| `00073_category_splits` | One payment split over several categories, and `transaction_lines` |
| `00074_receipt_reads` | What was read off a payment's receipts, for suggesting a split |
| `00075_receipt_uploads` | Bills added on their own, which become a transaction or join one |
| `00076_bill_connections` | Connection numbers on bills, and bills that wait for a person because something couldn't be read |
| `00077_agent_connections` | Outside agents that may use one budget, and what they see |
| `00078_memory` | The agent's long-term memory: episodes with the facts they link, feedback, and notes |
| `00079_refund_notices` | Refunds a shop has written about, until someone says whether to expect them |
| `00080_bill_files` | PDFs of emailed bills, and the mailbox of a document that came from one |
| `00081_agent_activity_privileges` | Restrict the session activity view and query text functions to privileged roles. Requires the catalog owner. Without it, cipher disables free-form SQL. Monitoring logins can use `pg_read_all_stats`. |
| `00082_user_removal` | Purge history of permanently removed budgets and retry local file cleanup |
| `00083_loan_split_edits` | Keep corrected loan allocations across approval and note edits |
| `00088_read_attached_receipts` | Whether a budget's receipts are read as soon as they're attached |
| `00089_notify_queued_jobs` | Notify `jobs_queued` when a job is queued, which wakes idle workers |
| `00090_expected_match_previous` | The category a credit had before a refund match moved it, so Undo can put it back |
| `00091_budget_transaction_ids` | `budget_transactions.id`: the transaction behind each row that counts in the budget |
| `00092_emailed_receipts` | Receipts that came by email, waiting for the payment they belong to |

## Commands (from `backend/go-pennywise-api`)

```bash
make migrate-up | migrate-down | migrate-status | migrate-version
make migrate-create name=add_foo   # next sequential file in this directory
```

## Before upgrading through version 40

Stop writers and back up the database. Use the Pennywise migration command.
Its preflight stops on duplicate assignments before version 40 can discard any
rows. Inspect all conflicting amounts and resolve each group before retrying.

```sql
SELECT budget_id, category_id, month, array_agg(id ORDER BY updated_at, id) AS ids,
       array_agg(budgeted ORDER BY updated_at, id) AS assignments
FROM monthly_budgets
GROUP BY budget_id, category_id, month HAVING count(*) > 1;
```

## Writing a migration

- **Change to a table already in the schema: add a new numbered file** with the
  `ALTER`. Never edit an applied file; databases that already ran it will not
  see the change. A new area gets a new file with `CREATE` statements.
- Name it `NNNNN_snake_case.sql`, numbers sequential from 1 with no gaps. The
  test in this directory fails on gaps, duplicates and a missing Down section.
  After rebasing onto a branch that added migrations, renumber yours to the end.
- Every file has `-- +goose Up` and `-- +goose Down`. Down undoes exactly what
  Up did, in reverse dependency order.
- Plain `CREATE`, not `IF NOT EXISTS`: a migration runs once, and silently
  skipping an object that already exists hides drift.
- Wrap a statement in `-- +goose StatementBegin` / `StatementEnd` only if it
  contains a semicolon of its own (`DO $$ ... $$`, functions).
- Put each type next to the table that uses it, indexes right after their table,
  and the *why* in comments (the schema already says the *what*).
- A new table the agent may read must also be added to the table lists in
  `00009_agent_readonly_rls` (GRANT, policy loop, Down) or in a new RLS
  migration of its own. Forgetting leaves the agent with no access, not too much.
- The only `ALTER`s in the baseline are the `accounts` <-> `payees` foreign key
  (the two tables reference each other) and enabling RLS.
- `document_blobs.body` uses inline `STORAGE EXTERNAL`, which needs PostgreSQL 16+.

## Existing databases

Databases built by the old 29-file history keep `goose_db_version` rows for
versions 1..29. Run `make migrate-baseline` once per such database (it must be at
the old version 29): it rewrites that table to versions 1..9 without touching the
schema. Until then, a new migration numbered 10+ would be refused as "missing".
Delete the `baseline` command once every environment has been adopted.
