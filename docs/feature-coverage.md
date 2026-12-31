# Pennywise regression testing and feature coverage

Use this guide to test a specific revision, reproduce a financial discrepancy, or choose the next untested workflow. Start with the [baseline](#run-the-baseline), then use the [financial scenarios](#reproduce-the-financial-scenarios) and [coverage matrix](#choose-the-next-workflow). Finish with the [evidence checklist](#record-and-hand-off-results).

> **Check the revision first.** The results below come from a local fixes branch. The original `dev` baseline does not contain the extra test files, application fixes or expanded CI jobs. A passing baseline alone cannot verify the 29 reported issues.

| Goal | Revision | How to proceed |
|---|---|---|
| Test current development | Current `dev` | Record the SHA, run the baseline and select gaps from the matrix. |
| Reproduce the original failures | `0d1eb03f` | Use the scenarios below and the [original reports and evidence](https://github.com/Rishabh-Kapri/pennywise-issues/tree/main/coverage/84eaa55c) from the private tracker. The linked evidence was collected at `84eaa55c`, one receipt fix before this baseline. |
| Verify the proposed fixes | `fix/financial-regressions` at `2b0c2f1a` | If this revision is available, run the same procedure in a separate clean checkout. The expanded suites are discovered there. Otherwise mark the missing checks **unavailable** and use the manual scenarios. |

## Run the baseline

Use Bash from a clean checkout with Go 1.26, a current Node 22 release, npm, GNU Make, Docker with Compose v2 and Python 3. Read the root and relevant service `AGENTS.md` files first. Use only synthetic data. The [demo setup](development.md#demo-and-isolation) supplies its own budget and integration stubs.

### 1. Capture the environment

Run the blocks from the repository root in the same Bash session. Stop and resolve setup failures before running tests. The evidence directory is private and outside the checkout. Use a fresh one for every revision.

```bash
export TZ=Asia/Kolkata
RUN=$(mktemp -d "${TMPDIR:-/tmp}/pennywise-qa.XXXXXXXX")
export RUN
printf 'Evidence directory: %s\n' "$RUN"
(
  set -eu
  git rev-parse HEAD
  git status --short --branch
  date -Is
  go version
  node --version
  npm --version
  docker compose version
) | tee "$RUN/environment.log"
```

If the checkout contains unrelated edits, use a clean checkout. Keep existing servers and databases untouched. Install dependencies once per checkout. On Linux, missing system libraries may require the [Chromium setup step](development.md).

```bash
(
  set -euo pipefail
  make setup 2>&1 | tee "$RUN/setup.log"
  npm --prefix android-frontend ci 2>&1 | tee "$RUN/android-install.log"
  (cd react-frontend && npx playwright test --list) | tee "$RUN/browser-inventory.log"
)
```

### 2. Run Go with a disposable PostgreSQL database

Without `PENNYWISE_TEST_DATABASE_URL`, repository tests can skip. This block starts pgvector on a random loopback port. The tests create and migrate their own databases. The exit trap removes only the container created here.

```bash
(
  set -euo pipefail
  db=$(docker run --rm -d -p 127.0.0.1::5432 -e POSTGRES_PASSWORD=test pgvector/pgvector:pg17)
  trap 'docker stop "$db" >/dev/null' EXIT
  for attempt in {1..60}; do
    if docker exec "$db" pg_isready -h 127.0.0.1 -U postgres >/dev/null 2>&1; then break; fi
    sleep 1
  done
  docker exec "$db" pg_isready -h 127.0.0.1 -U postgres
  port=$(docker port "$db" 5432/tcp)
  export PENNYWISE_TEST_DATABASE_URL="postgres://postgres:test@127.0.0.1:${port##*:}/postgres?sslmode=disable"
  make check-go 2>&1 | tee "$RUN/go-vet-and-test.log"
  cd backend
  go test -count=1 -timeout 120s -json ./shared/... ./go-pennywise-api/... ./ingest/... ./cipher/... \
    >"$RUN/go.jsonl"
)
```

Count top-level tests once. A package with no tests is different from a skipped test. Confirm that the reconciliation test actually ran. If the previous block failed, inspect the log and JSON events before interpreting any totals.

```bash
python3 - "$RUN/go.jsonl" <<'PY'
import collections, json, sys
counts = collections.Counter()
checkpoint = False
with open(sys.argv[1]) as events:
    for line in events:
        event = json.loads(line)
        action, test = event["Action"], event.get("Test", "")
        if action not in ("pass", "fail", "skip"):
            continue
        if test and "/" not in test:
            counts[action] += 1
        if action == "fail" or (test and action == "skip"):
            print(action, event["Package"], test)
        if test == "TestCheckpointRechecksLedger" and action == "pass":
            checkpoint = True
print("Top-level Go tests", dict(counts))
if not checkpoint:
    sys.exit("Missing passing PostgreSQL checkpoint test")
PY
```

For a focused rerun, replace the full `go test` command after `cd backend` in the database block with one of these commands. Check that the named tests appear in the output. Go can succeed when a pattern matches zero tests.

```bash
go test -count=1 -v ./shared/adapters/postgres \
  -run '^Test(DatedAccountOpening|CardOpeningReducesReadyToAssignOnce|EMIPlans|ExpectedPayments|ForecastBase|CheckpointRechecksLedger)$'
go test -count=1 -v ./cipher/internal/adapters/bankexport
# Only where the concurrency regression exists
go test -count=20 -v ./shared/adapters/postgres -run '^TestConcurrentRefundReservations$'
```

### 3. Check both clients and the full demo

Run each suite even if a different suite fails. Record failure exits separately. The Android command below discovers every test file, including files omitted by older npm scripts. Node checks use simulated mobile APIs.

```bash
(
  set -euo pipefail
  npm --prefix android-frontend run typecheck 2>&1 | tee "$RUN/android-types.log"
  cd android-frontend
  node --test --test-concurrency=1 --experimental-strip-types --no-warnings \
    --import ./test/register.mjs test/*.test.mts 2>&1 | tee "$RUN/android.log"
)
(set -o pipefail; make check-web 2>&1 | tee "$RUN/web.log")
(set -o pipefail; make smoke 2>&1 | tee "$RUN/smoke.log")
```

`make smoke` creates a unique Compose project, migrates a fresh demo database, runs Chromium and removes the stack. Preserve `artifacts/smoke-services.log`, `react-frontend/test-results/` and `react-frontend/playwright-report/` before another run overwrites them. Record whether the spec intercepts requests. A mocked provider response cannot verify the provider itself.

### 4. Isolate a browser failure

Replace the example spec with the failing file or `file:line` from the inventory. This rerun uses an independent demo. For an order-dependent failure, include the preceding spec in the same command, then try the failing spec alone. Do not edit React sources or start other demo networks mid-run.

```bash
(
  set -euo pipefail
  export COMPOSE_PROJECT_NAME="pw-retest-$(date +%s)-$$"
  export DEMO_WEB_PORT=0
  cleanup() {
    ./scripts/dev.sh logs --no-color >"$RUN/retest-services.log" 2>&1 || true
    ./scripts/dev.sh down --volumes --remove-orphans
  }
  trap cleanup EXIT
  ./scripts/dev.sh up
  address=$(./scripts/dev.sh port web 5173)
  export E2E_BASE_URL="http://127.0.0.1:${address##*:}"
  npm --prefix react-frontend run test:e2e -- e2e/loanPrepayments.spec.ts \
    2>&1 | tee "$RUN/retest.log"
)
```

For manual checks, replace the npm command inside that block with `printf '%s\n' "$E2E_BASE_URL"` and `read -r -p 'Press Enter after testing to remove this demo.'`. Open the printed address, choose **Try Demo** and capture requests in the browser network panel. The [Playwright helper](../react-frontend/e2e/support.ts) shows how to make authenticated requests with the selected budget's `X-Budget-ID`.

## Reproduce the financial scenarios

Create fresh accounts and unique payees for each case. Record opening values, submit the change, reload, then compare the transaction list, API response and relevant report. Use whole paise when constructing amounts. For each rejected write, confirm the stored state is unchanged. These are the **expected outcomes** even where an older revision reproduces a failure.

### Balances, transfers and reconciliation

| IDs | Setup and action | Expected result |
|---|---|---|
| F12, F40 | Open at ₹1,000.50 on the 15th. Spend ₹100 that day, then import ₹555 dated the 14th. | The 15th closes at ₹900.50. The earlier payment stays in history and does not increase the opening. |
| F40 | Verify a ₹100 statement at month-end with a ₹50 debit the next day and a rejected ₹1 credit. Edit the original ₹100 to ₹95. | The checkpoint becomes invalid. Reject a stale statement version and ₹95.01. A current ₹95 statement verifies. |
| F28 · #66 | Set opening cash to ₹1,000 and minimum to ₹2,000. Add ₹9,000 beyond a 30-day forecast, then a separate ₹9,000 deposit seven days ahead. | The shortfall is initially ₹1,000. Days 0–6 stay unchanged. Day 7 becomes ₹10,000. |
| F28 · #67 | Record four ₹2,250 debits last month. Add a paused income rule for the same payee on another account. | The first account's everyday-spending forecast stays unchanged. |
| F09, F18 · #68–69 | Try a transfer to a closed account. Separately delete a transaction, close its account and undo the deletion. | Neither path restores money to a closed account. Check both transfer legs. |
| F10 · #70–71 | Close an asset after valuing it at zero and try removing that valuation. On an open asset, save ₹1,500 today and try ₹4,200 tomorrow. | Net worth stays unchanged on the closed asset. Tomorrow returns HTTP 400 and today's value remains ₹1,500. |
| F39 · #58–61 | Import the CSV below. Repeat with both debit and credit populated on one row, an invalid final date, and a timestamped single day in newest-first order. | Credits retain their sign. Reject ambiguous amounts and invalid payments. Ordering must preserve the actual opening and closing balances. |

```csv
Date,Description,Amount,Direction,Balance
14/11/26,Deposit,500,Money In,1500
15/11/26,Snacks,40,Money Out,1460
```

The opening is ₹1,000 and the closing is ₹1,460. For the two-money-column variant, use `Date,Narration,Debit Amount,Credit Amount,Closing Balance` and a row with ₹200 debit and ₹50 credit. For the ordering variant, start with ₹1,000, spend ₹100 at 09:30 and receive ₹300 at 13:30. Both row orders must close at ₹1,200.

### Refunds, reports and write conflicts

| IDs | Setup and action | Expected result |
|---|---|---|
| F35, F38 · #51, #54 | Match a conversion credit to an EMI plan, then try it against a different refund. Delete a prior purchase before matching instalments to its replacement. | The credit cannot settle two claims. Only the live purchase receives the instalment. |
| F38 · #53, #56 | Accept a refund notice, then send a same-price notice with a different order reference. Against ₹1,000, try ₹700 plus ₹500, then two concurrent ₹600 claims on a fresh purchase. | Both orders remain visible. Reject the excess and accept only one concurrent claim. Check edits at ₹600 plus ₹400.01 too. |
| F15 · #75 | Select two transactions. In another client edit one before confirming delete. Then try selecting both current legs of a transfer. | A stale batch returns HTTP 412 and removes neither row. Current paired legs delete once. The request takes `ids` and an ID-to-version map named `versions`. Older apps send only `ids`, which skips the check. |
| F24, F27 · #76–77 | Start on the 15th, spend ₹800 on the 5th and ₹200 on the 16th. Link a transfer across different start dates. Separately credit ₹550 and spend ₹100. | Detail and totals agree on ₹200 and on the transfer's effective category. Show ₹450 net credit with the refund sign intact. |
| F31 · #72–73 | Transfer ₹4,500 to an asset and filter Investing by that asset. Spend ₹2,500 in one month and refund it the next. | The asset deposit remains visible. Spending retains both months with opposite signs even though the total is zero. |
| F20–F23 · #55, #62, #74, #78–79 | Compare category creation with a fresh read. Try merging Starting Balance. Delete a tag and undo a later note edit. Reuse a retired bank string, then edit a rule deleted by another client. | Category metadata agrees. The merge returns 409 without reclassifying income. Undo works. Reuse succeeds and a missing rule returns 404. |
| F32 · #63–65 | Switch a pending rule from automatic creation to tracking. Run through the final due date twice. Delete the last subscription with that filter active. | No stale posting. The final date runs once. Completed rules leave the due count and remaining rules become visible. |
| F36 · #57 | Mark a loan prepayment and read the revised interest after the save response. Repeat under delay. | The calculation uses the saved prepayment. Separate a premature assertion from a persisted interest error. |
| F54 · #52 | Spend ₹200 from carried money, leaving ₹800 available and no new assignment. Repeat with a negative balance. | The widget flags only the negative balance as over budget. |

## Choose the next workflow

Start with a gap that could silently change a balance or allow a stale write. Good first choices are concurrent statement edits **F40**, an account closing during a transfer **F09**, and overlapping bulk selections **F15**. Record one measurable outcome for the chosen gap before testing.

### Refresh the inventory

- Compare `git ls-tree -d --name-only HEAD:react-frontend/src/features` and `git ls-tree -d --name-only HEAD:android-frontend/src/features` with the matrix. Add missing workflows, including service-only paths. Keep existing F numbers stable.
- Map each workflow to actual cases in the Go JSON, browser inventory and Android file list. Count parameterized browser cases separately and repeated attempts once. Mark unexecuted scenarios explicitly.
- For route coverage, list registrations under `backend/go-pennywise-api/cmd/api/routes*.go`. Include route group prefixes. Match the method and path in the demo's request-completion logs, stripping query strings and matching literal routes before parameterized routes. Count each registered route once, keep error codes, and list routes with no hits. Track Cipher separately.
- Record the exact revision and whether each result came from live services, the demo, a test double or a device. Keep historical results separate from the new run.

### Historical results

On 30 December 2026 the local fixes run covered 57 workflows across 30 web and 31 Android feature directories, plus service-only paths. **28** rows received focused checks and **29** had baseline evidence. Each row still has an untested scenario.

| Suite | Result on the fixes branch | Boundary |
|---|---|---|
| Go | 1,132 top-level tests passed in 68 packages | PostgreSQL enabled. Another 22 packages had no tests. The simultaneous refund test also passed 20 repetitions. |
| Android | 30 test files passed | Node 22 with test doubles. No physical phone. |
| Chromium | 73 passed initially and 6 passed on retest | Five traces showed `ERR_NETWORK_CHANGED`. One job replay test assumed onboarding was unfinished. The corrected test passed immediately after onboarding. |
| Core API | 147 of 309 routes observed | Includes error responses. 162 routes were unobserved. The 25 Cipher routes had earlier evidence only. |

The browser run used current sources and rebuilt binaries mounted in the demo stack. The commands above use the repository's standard rebuild. Counts will change with the revision. A route hit records activity. Only assertions establish correctness.

**Reading the tables.** Focused rows list the new regression checks. Baseline rows list a sample of existing checks. A † marks a workflow touched by a retested browser case. Go names are test names or search fragments. Web and Android names are file stems under `react-frontend/e2e` and `android-frontend/test`. The numbered round specs refer to the fixes branch. Issue numbers belong to [pennywise-issues](https://github.com/Rishabh-Kapri/pennywise-issues/issues).

### Entry & identity

| ID | Workflow | Coverage | Test evidence | Next untested scenario |
|---|---|---|---|---|
| F01 | Public site, feature pages and legal links | Focused | `publicPages` | Keyboard focus, menu history and screen readers |
| F02 | Login, token refresh and logout | Baseline | Go · AuthService, AuthHandler / Android · apiRefresh | Google OAuth, logout-all and two signed-in users |
| F03 | Wizard, skipped steps and completion | Focused | `roundFour` | First budget on a new device and email import resume |
| F04 | Budget creation and switching | Baseline | Go · BudgetService / Web · budgetSwitch | Offline switch, delete and leave across clients |
| F05 | Members and invitations | Focused | `roundFour` | Invite acceptance, revocation and role changes with real clients |
| F06 | Document visibility preferences | Focused | `roundFour` | Second member access following opt-out and mailbox overrides |
| F07 | Household ownership, backfill and payer | Focused | `roundFour` | Link a pre-existing member and verify historical reports |
| F08 | API keys, user settings and devices | Baseline | Go · APIKey, RouteAuthMiddleware | Revoke active keys, unregister devices and delete a user |

### Ledger

| ID | Workflow | Coverage | Test evidence | Next untested scenario |
|---|---|---|---|---|
| F09 | Account creation, dependencies and closure <br>[#68](https://github.com/Rishabh-Kapri/pennywise-issues/issues/68), [#69](https://github.com/Rishabh-Kapri/pennywise-issues/issues/69) | Focused | `roundThree` | Close the destination while another client submits a transfer |
| F10 | Asset valuations and net worth <br>[#70](https://github.com/Rishabh-Kapri/pennywise-issues/issues/70), [#71](https://github.com/Rishabh-Kapri/pennywise-issues/issues/71) | Focused | `roundThree` | Midnight rollover on devices in different time zones |
| F11 | Search accounts, payees, categories and tags | Focused | `roundFour` | Accents, whitespace, archived and duplicate names |
| F12 | Single transaction, balance and reload | Baseline | Go · TxnCreate, TxnUpdate_ / Web · budget | Pending edits, pagination and reconnect |
| F13 | Location and map pins | Baseline | Go · TxnUpdateLocation | Live geocoding, permissions and selection while saving |
| F14 | Split, rejoin and refund allocations | Baseline | Go · Split / Web · splitPayment / Android · split | Rounding across three categories and partial refunds |
| F15 | Bulk delete and paired legs <br>[#75](https://github.com/Rishabh-Kapri/pennywise-issues/issues/75) | Focused | `roundFour`, `TestTxnBulkDelete_StaleSelectionRollsBackWholeBatch` / Web · bulkDelete | Two clients select overlapping transfer pairs in opposite order |
| F16 | Bulk review and approve | Baseline | Go · BulkApprove | Mixed pending and reviewed rows from two clients |
| F17 | Category moves, cover and carry-over | Baseline † | Go · MonthlyBudget, SuggestCovers / Web · budget, plan | Paise at month rollover and delayed balance refresh |
| F18 | Saved plan revisions and undo <br>[#69](https://github.com/Rishabh-Kapri/pennywise-issues/issues/69), [#74](https://github.com/Rishabh-Kapri/pennywise-issues/issues/74) | Focused | `roundFour`, `roundThree` | Undo after both a category move and a tag edit on separate devices |
| F19 | Weekly and monthly category goals | Focused | `roundFour` | End-of-month and leap-year cadence changes |
| F20 | Category notes and group maintenance <br>[#55](https://github.com/Rishabh-Kapri/pennywise-issues/issues/55) | Focused | `TestCategoryCreateResponseMatchesSavedRow` | Conflicting edits and migration between category groups |
| F21 | Tags and deleted references <br>[#74](https://github.com/Rishabh-Kapri/pennywise-issues/issues/74) | Focused | `roundThree` | Rename a tag during a bulk edit and refresh a second client |
| F22 | Payee maintenance and merge <br>[#62](https://github.com/Rishabh-Kapri/pennywise-issues/issues/62) | Focused | `roundTwo` | Repeated non-system merges and duplicate groups |
| F23 | Bank rule rename and stale save <br>[#78](https://github.com/Rishabh-Kapri/pennywise-issues/issues/78), [#79](https://github.com/Rishabh-Kapri/pennywise-issues/issues/79) | Focused | `roundFour` | Pattern precedence after moving a rule to another payee |
| F24 | Transfer review across start dates <br>[#76](https://github.com/Rishabh-Kapri/pennywise-issues/issues/76) | Focused | `roundFour` | Split legs and undo after linking |
| F25 | Transfer confirmation and replay | Focused | `roundFour` | Reconfirmation following an edit and statement reconciliation |

### Planning

| ID | Workflow | Coverage | Test evidence | Next untested scenario |
|---|---|---|---|---|
| F26 | Dashboard, pace and pressure | Baseline | Android · pressure | Dashboard loading failures and budget changes |
| F27 | Monthly review, effective spending and sign <br>[#76](https://github.com/Rishabh-Kapri/pennywise-issues/issues/76), [#77](https://github.com/Rishabh-Kapri/pennywise-issues/issues/77) | Focused | `roundFour` | Split credits and identical purchases across the cutoff |
| F28 | Forecast, balances and minimums <br>[#66](https://github.com/Rishabh-Kapri/pennywise-issues/issues/66), [#67](https://github.com/Rishabh-Kapri/pennywise-issues/issues/67) | Focused † | `roundThree` | Future posted payments overlapping estimated bills and salary |
| F29 | Goals, emergency fund and tracked assets | Baseline | Go · SpendGoal, CheckGoal / Web · plan | Goal changes after closing the funding account |
| F30 | What-if projections and health indicators | Baseline | Go · Scenario / Web · plan | Reopen saved scenarios after dates expire |
| F31 | Reports, spending, income and cash flow <br>[#72](https://github.com/Rishabh-Kapri/pennywise-issues/issues/72), [#73](https://github.com/Rishabh-Kapri/pennywise-issues/issues/73) | Focused | `roundThree`, `monthlyRefund` | Combined person and asset filters and exported monthly totals |
| F32 | Recurring, subscriptions and catch-up <br>[#63](https://github.com/Rishabh-Kapri/pennywise-issues/issues/63), [#64](https://github.com/Rishabh-Kapri/pennywise-issues/issues/64), [#65](https://github.com/Rishabh-Kapri/pennywise-issues/issues/65) | Focused † | `TestRecurringEditInvalidatesPendingRun`, `roundTwo`, `endedRule` | Two workers materializing the same final occurrence |
| F33 | Bills, upload, matching and bank settlement | Baseline † | Go · Bill / Web · bills, billUpload, billJobs / Android · bill | Real PDF ingestion, exact paise and duplicate settlement |
| F34 | Reminders and read state | Baseline | Go · Alerts, Reminder / Web · alerts | Read on a second device, delivery and time zone |
| F35 | Card purchases, credits and EMI plans <br>[#51](https://github.com/Rishabh-Kapri/pennywise-issues/issues/51), [#54](https://github.com/Rishabh-Kapri/pennywise-issues/issues/54) | Focused | `TestEMIPlans`, `refundLimits`, `TestDeletedPurchaseCannotClaimInstalment` | Replacement plans after a previously matched instalment is reversed |
| F36 | Loan setup, rate changes and prepayments <br>[#57](https://github.com/Rishabh-Kapri/pennywise-issues/issues/57) | Focused | `loanPrepayments` | Final instalment rounding and overlapping rate changes |
| F37 | Loan matching, settlement and reopening | Baseline † | Go · SettledLoan / Web · loanReview, loanSettlement | Reopen linked accounts after intervening edits |
| F38 | Expected payments, owed money and refunds <br>[#53](https://github.com/Rishabh-Kapri/pennywise-issues/issues/53), [#56](https://github.com/Rishabh-Kapri/pennywise-issues/issues/56) | Focused | `TestSeparateOrderAfterAccept`, `TestExpectedPayments`, `TestConcurrentRefundReservations`, `refundLimits` | Reopen a closed claim after another refund has settled |

### Imports

| ID | Workflow | Coverage | Test evidence | Next untested scenario |
|---|---|---|---|---|
| F39 | Statement files, CSV and PDF parsing <br>[#58](https://github.com/Rishabh-Kapri/pennywise-issues/issues/58), [#59](https://github.com/Rishabh-Kapri/pennywise-issues/issues/59), [#60](https://github.com/Rishabh-Kapri/pennywise-issues/issues/60), [#61](https://github.com/Rishabh-Kapri/pennywise-issues/issues/61) | Focused | `TestExportDirection`, `TestExportUnknownDirection`, `TestExportConflictingAmounts`, `TestExportTrailingPayment`, `TestExportSingleDayOrder` | Mixed date formats and newest-first rows without times |
| F40 | Reconciliation, checkpoints and matching | Focused | `TestCheckpointRechecksLedger` | Two live clients editing during statement verification |
| F41 | Receipts, OCR, documents and storage | Baseline | Go · Receipt, Photo / Web · documents, receiptSplit / Android · receipt, reading | Real OCR, offline cache, failed downloads and access changes |
| F42 | Mail connections, sync and backfill | Baseline | Go · Gmail, Backfill | Live OAuth renewal, mailbox push and interrupted catch-up |
| F43 | Message ingestion and duplicate handling | Baseline | Go · Ingest, Dedup | Full Gmail or SMS to queue to ledger with redelivery |
| F44 | Bank SMS capture and sign-out | Baseline | Go · SMS / Android · smsForwarder, smsImport, smsSignOut | Android device permissions, offline queue and reboot |
| F45 | Classification, embeddings and learning | Baseline | Go · Predict, Embedding, Lookup | Provider-backed categorization and correction round trip |
| F46 | Review queue, reruns and model input | Baseline † | Go · Waiting, PredictionHandler / Web · runAgain, sentToModel / Android · review, sentRequest | Real paused job resumed on another client |
| F47 | Background jobs, retries and schedules | Baseline | Go · JobBroker, JobStore, JobSchedule / Web · jobSchedules, billJobs / Android · jobTree | Worker termination, cleanup scheduling and concurrent claim |

### Assistant

| ID | Workflow | Coverage | Test evidence | Next untested scenario |
|---|---|---|---|---|
| F48 | Chat, streams, history and tools | Baseline | Go · Conversation, AgentRun, Chat / Web · chatModels, chatSwitching, chatTools / Android · agentStream, chatModels | Provider cancellation, long answers and live reconnection |
| F49 | Learned memory, search and deletion | Baseline | Go · Remember, LearnTransaction / Web · memory / Android · learned | Durable corrections after a new model session |
| F50 | External agent connections and MCP | Baseline † | Go · MCP, AgentConnection / Web · connectedAgents | Revoke mid-session, change scope and repeat from another client |
| F51 | Providers, model selection and disclosure | Baseline | Go · AIProvider, ProviderURL, ModelNames / Web · modelPicker, modelPrivacy / Android · listedModels | Real provider credentials, billing and usage limits |

### Platform

| ID | Workflow | Coverage | Test evidence | Next untested scenario |
|---|---|---|---|---|
| F52 | Live events and sessions | Baseline | Go · Websocket, JobUpdateForwarder | Two live devices, reconnect and event ordering |
| F53 | Push notifications and deep links | Focused | `pushRoundFour` | Foreground, background and signed-out delivery on Android |
| F54 | Watch and home widgets <br>[#52](https://github.com/Rishabh-Kapri/pennywise-issues/issues/52) | Focused | `pressureCarryover` | Device refresh after rollover, logout and stale cache |
| F55 | Android distribution and update checks | Baseline | Android · latestApk, previewPlan | Install, migrate data and verify the APK on a device |
| F56 | Shared text and currency input | Baseline | Android · emoji, expression | Locale input, screen reader output and keyboard navigation |
| F57 | Database migrations, queue and service operations | Baseline | Go · Migration, JobBroker | Upgrade a populated database, rollback and restore |

## Record and hand off results

1. **Establish the baseline.** Record the revision, time zone, fixture values and environment. Run the smallest reproducer twice on fresh data. For a race, record both request orders and which operation committed.
2. **Compare independent evidence.** Capture the visible symptom, method and route, response status and redacted body, relevant terminal output and a fresh read after reload. Include a screenshot or trace for UI bugs. Remove tokens, cookies, real financial data and personal information before sharing.
3. **Classify the result.** Keep first attempts and retests separate. Record failed, passed, skipped, blocked and untested cases explicitly. If a trace shows network changes, repeat on an isolated stack with the original timeout. If a test depends on earlier state, replay the pair in order.
4. **Track the cause.** Search the [private tracker](https://github.com/Rishabh-Kapri/pennywise-issues/issues) for the same behavior. When issue filing is in scope, add evidence to an existing issue or file a new one for a distinct confirmed cause. Link related symptoms and list each affected workflow.
5. **Verify the fix.** Run the reproducer against both revisions with the same inputs, then rerun the full baseline. Check [Validate](../.github/workflows/check.yml) on the target revision. At `0d1eb03f` it ran Go, web and smoke without a PostgreSQL service for Go or an Android job. Local results and hosted CI results must be reported separately.
6. **Clean up.** Confirm the disposable containers, networks and volumes are gone. Remove only resources created by this run. Retain sanitized evidence, and report any inaccessible services or device-only checks.

### Copyable result record

```text
Workflow ID and scenario
Revision, environment and time zone
Fixture and opening balances
Minimal steps and command
Expected result and arithmetic
Observed UI, HTTP status and stored values after reload
First run and repeat outcomes
Evidence links and related issues
Regression test and full-suite results
Remaining gap and cleanup status
```
