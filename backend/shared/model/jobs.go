package model

import "github.com/google/uuid"

// Queue names and job types. There is no routing: every Enqueue names its
// queue (job.WithQueue), and a worker claims from the queues it is given.

// Queues.
const (
	// QueueCipher: cipher's worker. Classifies messages: is it a
	// transaction, extract the details, predict payee and category.
	QueueCipher = "cipher"
	// QueueIngest: ingest's worker. Syncs connected mailboxes and manages
	// their provider watches.
	QueueIngest = "ingest"
	// QueuePennywise: go-pennywise-api's worker. Writes what cipher decided:
	// the transaction and the pipeline run history.
	QueuePennywise = "pennywise"
)

// Job types. The payload of each is noted next to it.
const (
	// JobTypeMessageReceived: one accepted message, from any source (email,
	// SMS, API), for one budget (the job's BudgetID). Queued by ingest;
	// payload ReceivedMessage.
	JobTypeMessageReceived = "message.received"

	// JobTypeMailboxChanged: a mail provider reported new activity in a
	// connected mailbox (a Gmail push). The handler fetches from the
	// connection's stored cursor. Queued by ingest's push receiver; payload
	// MailboxChanged.
	JobTypeMailboxChanged = "mailbox.changed"

	// JobTypeMailboxBackfill: import emails the user chose from a connected
	// mailbox. Each becomes a message.received child. Queued on QueueIngest by
	// POST /api/ingest/connections/:id/backfill; payload MailboxBackfill.
	JobTypeMailboxBackfill = "mailbox.backfill"

	// JobTypeMailboxStartWatch: start (or renew) a connection's provider
	// watch. Stopping one is done in the request, not as a job.
	JobTypeMailboxStartWatch = "mailbox.watch.start"

	// JobTypeMessageExtract, JobTypeMessageVerify, JobTypeMessageLookup,
	// JobTypeMessagePredict: cipher's classification steps (extract fields,
	// check them against the message, look up memory and rules, predict).
	// Queued by cipher on QueueCipher; payloads in messagePipeline.go.
	JobTypeMessageExtract = "message.extract"
	JobTypeMessageVerify  = "message.verify"
	JobTypeMessageLookup  = "message.lookup"
	JobTypeMessagePredict = "message.predict"

	// JobTypeTransactionCreate: create the transaction and its cipher
	// prediction, then tell the clients. Queued by cipher on QueuePennywise;
	// payload TransactionCreatePayload.
	JobTypeTransactionCreate = "transaction.create"

	// JobTypeTransactionLearn: a person's own choice made a transaction, so its
	// merchant can be learned. Queued on QueuePennywise by pipeline.report;
	// payload TransactionLearnPayload. Queues JobTypePaymentRemember.
	JobTypeTransactionLearn = "transaction.learn"

	// JobTypeStatementFetch: download the PDF attachments of an email the
	// check step called a statement. Queued by cipher on QueueIngest;
	// payload StatementFetchPayload.
	JobTypeStatementFetch = "statement.fetch"
	// JobTypeStatementImport: create a statement import from a fetched PDF
	// and queue its statement.extract with the budget's saved passwords.
	// Queued by ingest on QueuePennywise; payload StatementImportPayload.
	JobTypeStatementImport = "statement.import"

	// JobTypePipelineReport: record how one message ended. Queued on
	// QueuePennywise by whichever step ended it; payload PipelineReportPayload.
	JobTypePipelineReport = "pipeline.report"

	// JobTypeStatementExtract: read the rows out of an uploaded statement PDF.
	// Queued on [QueueCipher] by the API's statement upload; payload
	// StatementInput. Queues JobTypeStatementSave with what it read.
	JobTypeStatementExtract = "statement.extract"

	// JobTypeStatementSave: save extracted rows onto their statement import.
	// Queued on [QueuePennywise] by statement.extract; payload
	// StatementSavePayload.
	JobTypeStatementSave = "statement.save"

	// JobTypeReceiptRead: read the receipts attached to a transaction, for a
	// suggested split. Queued on [QueueCipher] when the user asks; payload
	// ReceiptReadPayload. Cipher saves the reading itself, so what was bought
	// isn't kept in another job.
	JobTypeReceiptRead = "receipt.read"

	// JobTypeReceiptSave: turn a bill added on its own into a transaction, or
	// attach it to the payment it belongs to. Queued on [QueuePennywise] by
	// receipt.read; payload ReceiptSavePayload. Nothing follows it.
	JobTypeReceiptSave = "receipt.save"

	// JobTypeReceiptRemember: bring the agent's memory of a payment's receipt in
	// line with the payment and the reading as they are now, including gone.
	// Queued on [QueueCipher] by the API after either changes; payload
	// ReceiptRememberPayload. Safe to repeat. Nothing follows it.
	JobTypeReceiptRemember = "receipt.remember"

	// JobTypePaymentRemember: bring the agent's memory of payments' merchants in
	// line with the payments as they are now, including deleted. Queued on
	// [QueueCipher] by the API after a person confirms, refiles or deletes them;
	// payload PaymentRememberPayload. Safe to repeat. Nothing follows it.
	JobTypePaymentRemember = "payment.remember"

	// JobTypeBillRead: read the PDF of an email the check step called a bill.
	// Queued on [QueueCipher] by message.received; payload
	// MessageExtractPayload. The PDF is fetched while it runs and never kept.
	JobTypeBillRead = "bill.read"

	// JobTypeBillSave: put a bill read from a message on the budget's upcoming
	// bills. Queued on [QueuePennywise] by message.extract or bill.read; payload
	// BillSavePayload. Nothing follows it.
	JobTypeBillSave = "bill.save"

	// JobTypeRefundSave: ask whether to expect the refund a shop announced.
	// Queued on [QueuePennywise] by message.extract; payload RefundSavePayload.
	// Safe to repeat. Nothing follows it.
	JobTypeRefundSave = "refund.save"

	// JobTypeReceiptEmail: read what was bought off a shop's email. Queued on
	// [QueueCipher] by message.received; payload MessageExtractPayload.
	JobTypeReceiptEmail = "receipt.email"

	// JobTypeReceiptMatch: put an emailed receipt on the payment it belongs to,
	// or keep it until that arrives. Queued on [QueuePennywise] by
	// receipt.email; payload ReceiptMatchPayload. Safe to repeat.
	JobTypeReceiptMatch = "receipt.match"

	// JobTypeJobsPrune: clear a budget's old finished jobs. Queued on
	// [QueuePennywise] by the schedule its owner turned on; payload JobsPrune.
	// Nothing follows it.
	JobTypeJobsPrune = "jobs.prune"
)

// JobsPrune is the payload of JobTypeJobsPrune.
type JobsPrune struct {
	KeepDays int `json:"keepDays"`
}

// JobsPruneScheduleName is the job_schedules name of a budget's JobTypeJobsPrune.
func JobsPruneScheduleName(budgetID uuid.UUID) string {
	return "jobs.prune:" + budgetID.String()
}
