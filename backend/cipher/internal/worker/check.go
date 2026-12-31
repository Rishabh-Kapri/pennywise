package worker

import (
	"context"
	"encoding/json"
	"regexp"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/llmusage"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/jobrunner"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/pipeline"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
)

// messageReceived handles model.JobTypeMessageReceived, the entry point for
// every source (email, SMS, API). It asks whether the message reports a
// completed transaction at all, which filters out OTPs, newsletters and
// reminders before any paid extraction.
//
// Yes queues message.extract. No ends the message as not_transaction. An answer
// either way that it wasn't sure of parks the message for a person.
func messageReceived(deps MessageDeps) jobrunner.HandlerFunc {
	return messageStep(deps, func(p *model.ReceivedMessage) *model.ReceivedMessage { return p }, messageJob.check)
}

func (m messageJob) check(ctx context.Context, msg model.ReceivedMessage) (json.RawMessage, error) {
	switch msg.Source {
	case model.MessageSourceAPI, model.MessageSourceEmail, model.MessageSourceSMS:
	default:
		return nil, errs.New(errs.CodeJobInvalidOption, "invalid message source: %s", msg.Source)
	}

	if routedStatement(ctx) {
		// An earlier attempt read this as a statement and queued its fetch.
		return m.routeStatement(ctx, ports.TxnVerdict{MessageType: ports.StatementMessageType})
	}

	jobrunner.ReportProgress(ctx, job.Progress{Message: "Checking the message"})
	checker, err := m.Pipeline.Check(ctx, m.budgetID)
	if err != nil {
		return m.failed(ctx, pipeline.StepCheck, errs.Wrap(errs.CodeMessageCheckFailed, "pick check adapter", err), nil)
	}
	verdict, err := checker.Check(llmusage.WithPurpose(ctx, model.LLMPurposePipelineCheck), toPortMessage(msg))
	if err != nil {
		return m.failed(ctx, pipeline.StepCheck, errs.Wrap(errs.CodeMessageCheckFailed, "check transaction", err), nil)
	}
	if verdict.MessageType == ports.PaymentFailedMessageType && !mentionsPayment(msg) {
		// A model that saw blanks can take any "failed" for a payment.
		logger.Logger(ctx).Info("a failed payment without a word about money, so not one")
		verdict.MessageType = ports.NoneMessageType
	}
	extract := model.MessageExtractPayload{Message: msg, Verdict: toModelVerdict(verdict)}

	// A statement isn't a transaction: its PDF is read on its own path.
	if verdict.MessageType == ports.StatementMessageType {
		return m.routeStatement(ctx, verdict)
	}
	// A bill asks for a payment, so it never becomes a transaction. A sender
	// nobody vouched for could make up a bill, so theirs isn't read.
	if asksForPayment(extract.Verdict.MessageType) && !verdict.IsTransaction {
		if msg.UnverifiedEmail() {
			return m.finish(ctx, model.MessageOutcomeNotTransaction,
				"a bill, but its sender could not be verified", verdict)
		}
		if verdict.MessageType == ports.BillMessageType && len(billFiles(msg)) > 0 {
			return m.next(ctx, model.JobTypeBillRead, extract, verdict)
		}
		return m.next(ctx, model.JobTypeMessageExtract, extract, verdict)
	}
	// Only the bank's own alert about a refund counts as a transaction.
	if verdict.MessageType == ports.RefundMessageType && !verdict.IsTransaction {
		if msg.UnverifiedEmail() {
			return m.finish(ctx, model.MessageOutcomeNotTransaction, "a refund message, but its sender could not be verified", verdict)
		}
		return m.next(ctx, model.JobTypeMessageExtract, extract, verdict)
	}
	if readsEmailedReceipt(msg, verdict) {
		return m.next(ctx, model.JobTypeReceiptEmail, extract, verdict)
	}
	disagrees := m.disagrees(ctx, verdict)
	if m.shouldPark(ctx, pipeline.StepCheck, verdict.Confidence) || disagrees {
		// Continuing is the person saying that it is a transaction.
		resume, err := m.resumeJob(model.JobTypeMessageExtract, func(msg model.ReceivedMessage) any {
			extract.Message = msg
			extract.Verdict.IsTransaction = true
			return extract
		})
		if err != nil {
			return nil, err
		}
		return m.park(ctx, "Not sure this is a transaction.", model.MessageReview{
			Step: string(pipeline.StepCheck), Reason: model.ReviewReasonUnsure,
			Confidence: verdict.Confidence, Resume: resume,
		}, verdict)
	}
	if !verdict.IsTransaction {
		reason := "not a transaction"
		if verdict.MessageType == ports.ReceiptMessageType {
			reason = "a receipt, not a transaction"
		}
		return m.finish(ctx, model.MessageOutcomeNotTransaction, reason, verdict)
	}
	return m.next(ctx, model.JobTypeMessageExtract, extract, verdict)
}

// paymentRe is what a message about a failed payment can't do without.
var paymentRe = regexp.MustCompile(`(?i)₹|\b(?:rs\.?|inr|usd)\s?\d|[$€£]\s?\d|\b(?:pay|paid|payments?|autopay|mandates?|e-mandates?|debit(?:ed)?|charged?|emis?|nach|ecs|upi|cards?|invoices?|bills?|billing|premium|subscriptions?|insufficient|instal?lments?|standing instructions?)\b`)

// mentionsPayment looks at the message itself, before any of it is hidden.
func mentionsPayment(msg model.ReceivedMessage) bool {
	return paymentRe.MatchString(toPortMessage(msg).LinesText())
}

// routeStatement sends a statement email's PDFs to ingest (statement.fetch),
// which downloads them and queues their import. The message itself ends here
// as a statement. One without a PDF (a "your statement is ready" notice) ends
// as not a transaction. With the statement pipeline's email step off, the
// PDFs aren't fetched: the budget reads its statements from uploads only.
func (m messageJob) routeStatement(ctx context.Context, verdict ports.TxnVerdict) (json.RawMessage, error) {
	msg, output := m.msg, toModelVerdict(verdict)
	var pdfs []model.MessageAttachment
	for _, a := range msg.Attachments {
		if a.IsPDF() {
			pdfs = append(pdfs, a)
		}
	}
	if msg.Source != "email" || msg.MailAccount == "" || len(pdfs) == 0 {
		return m.finish(ctx, model.MessageOutcomeNotTransaction, "a statement notice without a PDF", output)
	}
	if m.StatementSteps != nil {
		on, err := m.StatementSteps.Enabled(ctx, m.budgetID, pipeline.StepStatementEmail)
		if err != nil {
			return nil, err
		}
		if !on {
			return m.finish(ctx, model.MessageOutcomeStatement,
				"a statement: reading statements from email is turned off, so its PDF wasn't fetched", output)
		}
	}
	if msg.UnverifiedEmail() {
		return m.park(ctx, "The sender could not be verified. Upload the statement manually after checking its origin.",
			model.MessageReview{Step: string(pipeline.StepCheck), Reason: model.ReviewReasonUnverifiedSender}, output)
	}
	if _, err := jobrunner.EnqueueNext(ctx, m.Broker, m.job,
		model.JobTypeStatementFetch, model.QueueIngest, msg.IdempotencyKey(m.budgetID),
		model.StatementFetchPayload{
			Provider:    msg.Provider,
			MailAccount: msg.MailAccount,
			MessageID:   msg.ExternalID,
			Subject:     msg.Subject,
			Attachments: pdfs,
		},
	); err != nil {
		return nil, err
	}
	return m.finish(ctx, model.MessageOutcomeStatement, "a statement: its PDF is being read", output)
}

// disagrees reports a check that calls the message one kind of thing and then
// says the opposite about it being a transaction. One of the two is wrong,
// however sure it was. A checker that names no kind can't disagree.
func (d MessageDeps) disagrees(ctx context.Context, v ports.TxnVerdict) bool {
	if v.MessageType == "" || v.IsTransaction == (v.MessageType == ports.TransactionMessageType) {
		return false
	}
	if !d.ParkLowConfidence {
		logger.Logger(ctx).Info("check disagrees with itself, would park for review", "messageType", v.MessageType)
		return false
	}
	return true
}
