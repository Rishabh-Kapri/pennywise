# Backend invariant audit · second pass

Reviewed the active API, Cipher, ingest and shared Go module, plus the retired Gmail and Temporal services. Baseline commit `e93f8d46`. The experimental file parser is outside the deployed application.

## Counterexamples and regression coverage

| Area | Counterexample | Change and evidence |
|---|---|---|
| Mailbox job controls | Editors could restart mailbox work through individual or bulk job actions. History could remain visible after disconnection. | Require ownership for mailbox operations and check current account membership for system jobs. Test both the service and SQL filters in `TestEditorCannotManageMailboxViaJobs` and `TestBulkRetryMailboxScope`. |
| Review actions | A delayed Continue could match the parked status of a later review. | Match the report ID and status in the same update, including rollback after enqueue failure. See `TestInboundMessageRejectsStaleActionsAfterAnotherReview`. |
| Pipeline learning | An old report could queue learning even when the database rejected its result. | Reject older report timestamps during reprocessing and suppress learning for superseded reports. See `TestStaleReportDoesNotQueueLearning`. |
| Mailbox cursor | A renewal reads 1000. Sync saves 1050. Renewal writes 1000 again. | Renewal preserves the database cursor. A sync must match its starting cursor and a live, unpaused mailbox. `TestMailConnectionRepository` interleaves stale and current writes. |
| Recovery | A message arrives between the provider snapshot and the database commit. Searching from commit time after expiration misses it. | Save the fetch start time and the cursor together. Watch replacement also saves expiry in that write. `TestExpiredCursorRecoversOnlyAfterDelivery` covers a failed enqueue. |
| Attachments | Two PDFs share a filename. Each download chooses the first. An attached email can also supply the outer message body. | Select the matching filename occurrence, check downloaded size and skip attached message bodies. See `TestAttachmentsListedAndDownloaded` and `TestBodyIgnoresAttachedEmail`. |
| Email classification | A missing sender verdict was accepted. The statement branch bypassed the transaction service. CSS can require layout to determine visibility. | Missing or failed verdicts require review. Statement fetch requires a positive verdict. Detected ambiguous CSS goes to review before model calls. See `TestUnverifiedStatementNeverFetchesAttachments` and `TestAmbiguousEmailBypassesClassifier`. |
| Currency | An extraction says “dollars” but the normalized ISO field is empty. | Check both the extracted and normalized values. `TestCreateTransactionParksAForeignCurrency` covers this path. |
| Refresh | Logout revokes a session between lookup and rotation. The failed rotation was treated as a simultaneous refresh. | The database rejects expired sessions. A lost rotation requires a live session with the matching previous hash inside the grace period. See `TestRefreshLosesRaceToLogout`. |
| Delivery ownership | Release or manual retry can reuse the same attempt number on the same worker. | Each runner claim gets a fresh UUID in the owner string. Late writes must still match the current owner. See `TestEachDeliveryHasDistinctOwnership`. |
| Transfers | One leg changes status while the other fails its conditional update. | Abort the enclosing database transaction on a missing or drifted counterpart. See `TestTxnUpdateStatus_TransferRejectsPartialTransition`. |
| Recurring payments | A user changes the amount without changing the date after the scheduler reads the rule. A stale edit can also restore a booked date. | Reserve the occurrence against the booking fields before creating it, in one transaction. Reject dates at or before the last booking. See `TestMoney_RecurringRules`. |
| Reports | SQL comparisons with a missing card-group ID suppress ordinary expenses. Tracking or unrelated accounts can enter totals. | Use null-safe comparisons and scope account joins. `TestSpendingWithoutCardGroup` and `TestReportScopesAgreeOnBudgetAndTrackingAccounts` run the report queries on Postgres. |
| Inbound links | A missing transaction or one owned by another budget survives a filter that only checks deletion. | Require a live transaction in the same budget. See `TestInboundMessageRepo_ReportsMoveOnlyAProcessingRow`. |
| Agent | A role with an explicit session advisory-lock grant passed startup checks. Spending queries included tracking accounts. | Check the session-lock overloads and limit spending queries to live budget accounts. Tested the role query before and after granting one overload in a rolled-back Postgres transaction. |
| Retired services | A failed workflow start was remembered and acknowledged. Partial Gmail reads appeared successful. Logs included email bodies and predictions. | Acknowledge only durable or duplicate starts and discard malformed pushes. Read all history pages, propagate fetch failures and remove payload logging. See `TestPushRetriesFailedStart` and `TestGetMessageHistory`. Temporal replay gates are unchanged. |

## Verification limits

The database checks used disposable Postgres 17 with pgvector and Redis 7. The service tests used fake Gmail and Temporal responses. No production mailbox, live Pub/Sub subscription, OAuth provider or deployed Temporal cluster was exercised.

The cursor argument assumes an ordered provider history, an accurate clock and messages still discoverable by the recovery search. A deleted message can disappear from that search. The HTML sanitizer recognizes a subset of CSS and cannot prove equivalence to a particular mail client. A positive sender verdict authenticates a domain, not its business relationship with a user. Existing queued payloads do not acquire new metadata retroactively.

These checks cover specific counterexamples. They do not prove every possible interleaving, external failure or rendering.
