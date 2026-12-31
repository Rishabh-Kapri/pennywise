package worker

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/llmusage"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/jobrunner"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
)

// maxReceiptText is more than any real receipt email needs, and what a model
// can read at once.
const maxReceiptText = 24_000

// readsEmailedReceipt reports whether a message is a receipt worth reading: an
// email, since a text only says that something was ordered.
func readsEmailedReceipt(msg model.ReceivedMessage, verdict ports.TxnVerdict) bool {
	return verdict.MessageType == ports.ReceiptMessageType && !verdict.IsTransaction &&
		msg.Source == model.MessageSourceEmail && msg.MailAccount != "" && !msg.UnverifiedEmail()
}

// receiptEmail handles model.JobTypeReceiptEmail: it reads what was bought off a
// shop's email, with a model on the owner's own server, since order emails say
// where someone lives. The API puts it on the payment it belongs to. It never
// becomes a transaction: the bank's own alert does.
func receiptEmail(messages MessageDeps, deps ReceiptDeps, bills BillDeps) jobrunner.HandlerFunc {
	messageIn := func(p *model.MessageExtractPayload) *model.ReceivedMessage { return &p.Message }
	return messageStep(messages, messageIn, func(m messageJob, ctx context.Context, _ model.MessageExtractPayload) (json.RawMessage, error) {
		on, _, err := deps.Reads.Automatic(ctx, m.budgetID)
		if err != nil {
			return nil, err
		}
		if !on {
			return m.finish(ctx, model.MessageOutcomeNotTransaction, "a receipt: reading receipts by themselves is turned off in Settings → Documents", nil)
		}
		jobrunner.ReportProgress(ctx, job.Progress{Message: "Reading the receipt"})
		text := displayText(m.msg)
		receipt, err := readEmailedReceipt(ctx, deps, bills, m)
		if errs.HasCode(err, errs.CodeAIProviderNotConfigured) || errs.HasCode(err, errs.CodeAIModelNotAllowed) {
			return m.finish(ctx, model.MessageOutcomeNotTransaction, "a receipt: only a model on your own server may read it, and none is set up", nil)
		}
		if err != nil {
			if wait := waitForServer(ctx, m.job, err); wait != nil {
				return nil, wait
			}
			return nil, err
		}
		if problem := receiptEmailProblem(receipt); problem != "" {
			return m.finish(ctx, model.MessageOutcomeNotTransaction, problem, nil)
		}
		// Its categories only save time later, so it's kept without them too.
		if sorter, err := deps.Pipeline.Sort(ctx, m.budgetID); err != nil {
			logger.Logger(ctx).Warn("emailed receipt left without categories", "error", err)
		} else if sorted, err := sortReceipt(ctx, deps, m.budgetID, sorter, receipt); err == nil {
			receipt = sorted
		} else if ctx.Err() != nil {
			return nil, err
		} else {
			logger.Logger(ctx).Warn("emailed receipt left without categories", "error", err)
		}
		if _, err := jobrunner.EnqueueNext(ctx, m.Broker, m.job, model.JobTypeReceiptMatch, model.QueuePennywise,
			m.msg.IdempotencyKey(m.budgetID), model.ReceiptMatchPayload{Message: m.msg, Receipt: receipt, Text: text}); err != nil {
			return nil, err
		}
		return m.finish(ctx, model.MessageOutcomeReceipt, "a receipt: it goes on the payment it belongs to",
			map[string]any{"party": receipt.Shop, "amount": receipt.Total, "items": len(receipt.Items)})
	})
}

// receiptEmailProblem says why what was read can't be matched to a payment.
func receiptEmailProblem(r model.Receipt) string {
	switch {
	case r.Total <= 0:
		return "a receipt, but it doesn't clearly say how much was paid"
	case r.Currency != "" && r.Currency != model.BudgetCurrency:
		return "a receipt in another currency (" + r.Currency + ")"
	case len(r.Items) == 0:
		return "a receipt, but it doesn't say what was bought"
	}
	return ""
}

// readEmailedReceipt reads the email, and the PDF on it when the email itself
// doesn't list what was bought.
func readEmailedReceipt(ctx context.Context, deps ReceiptDeps, bills BillDeps, m messageJob) (model.Receipt, error) {
	reader, err := deps.Pipeline.Email(ctx, m.budgetID)
	if err != nil {
		return model.Receipt{}, err
	}
	ctx = llmusage.WithPurpose(ctx, model.LLMPurposeReceiptRead)
	text := toPortMessage(m.msg).LinesText()
	short := []rune(text)
	receipt, err := reader.ReadReceiptText(ctx, string(short[:min(len(short), maxReceiptText)]))
	if err != nil {
		return receipt, err
	}
	if !statesAmount(text, receipt.Total) {
		receipt.Total = 0 // a model can add up, or make up, a total
	}
	if receiptEmailProblem(receipt) == "" || bills.File == nil {
		return receipt, nil
	}
	for _, f := range billFiles(m.msg) {
		pdf, err := bills.File(ctx, f)
		if err != nil {
			return receipt, err
		}
		pages, err := deps.Pages.Pages(ctx, [][]byte{pdf})
		var unreadable *errs.Error
		if errors.As(err, &unreadable) && unreadable.Code == errs.CodeInvalidArgument {
			continue
		}
		if err != nil {
			return receipt, err
		}
		if fromPDF, err := reader.ReadReceipt(ctx, pages); err != nil {
			return receipt, err
		} else if receiptEmailProblem(fromPDF) == "" {
			return fromPDF, nil
		}
	}
	return receipt, nil
}
