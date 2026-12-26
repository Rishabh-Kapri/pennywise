package worker

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/billread"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/llmusage"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/jobrunner"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/google/uuid"
)

// BillDeps are what bill.read runs with.
type BillDeps struct {
	// Reader builds the budget's model for reading pictures, the one receipts use.
	Reader func(ctx context.Context, budgetID uuid.UUID) (ports.BillReader, error)
	Pages  ports.BillPages
	// File downloads a file attached to an email.
	File func(ctx context.Context, req model.MailFileRequest) ([]byte, error)
}

// maxBillPDFs stops an email with many files from costing a call for each.
const maxBillPDFs = 3

const failedPayment = "This automatic payment didn't go through. You may need to pay it yourself."

// asksForPayment reports whether a message belongs in upcoming bills.
func asksForPayment(t model.InboundMessageType) bool {
	return t == model.BillMessageType || t == model.MandateMessageType || t == model.PaymentFailedMessageType
}

// billFiles are the PDFs a bill may be in.
func billFiles(m model.ReceivedMessage) []model.MailFileRequest {
	if m.Source != model.MessageSourceEmail || m.MailAccount == "" {
		return nil
	}
	var out []model.MailFileRequest
	seen := map[string]int{}
	for _, a := range m.Attachments {
		occurrence := seen[a.FileName]
		seen[a.FileName]++
		if a.IsPDF() && len(out) < maxBillPDFs {
			out = append(out, model.MailFileRequest{Account: m.MailAccount, ExternalID: m.ExternalID, FileName: a.FileName, Occurrence: occurrence})
		}
	}
	return out
}

// billRead handles model.JobTypeBillRead: it reads the PDF of a bill email, with
// a model on the owner's own server. While that is off, or there is none, fixed
// rules read the amount and due date, and otherwise the bill waits for it.
// When no PDF gives an amount and due date, the email's own text is used, and
// when that lacks them too the bill waits for the user with the reason. A
// failure that may pass is retried first.
func billRead(deps WorkerDeps) jobrunner.HandlerFunc {
	return func(ctx context.Context, j *job.Job) (json.RawMessage, error) {
		ctx, budgetID, err := jobrunner.BudgetContext(ctx, j)
		if err != nil {
			return nil, err
		}
		p, err := jobrunner.DecodePayload[model.MessageExtractPayload](j)
		if err != nil {
			return nil, err
		}
		jobrunner.ReportProgress(ctx, job.Progress{Message: "Reading the bill"})
		bill, err := readBillPDF(ctx, deps.Bills, budgetID, billFiles(p.Message))
		if noModel(err) {
			// Its text never goes to a cloud model, but it can be read by rules.
			if ruled, ok := billByRules(ctx, deps, budgetID, p.Message); ok {
				return saveBill(ctx, deps, j, budgetID, p.Message, ruled)
			}
			if wait := waitForServer(ctx, j, err); wait != nil {
				return nil, wait
			}
		}
		if err != nil {
			if !errs.HasCode(err, errs.CodeInvalidArgument) && (j.Attempt < j.MaxAttempts || ctx.Err() != nil) {
				return nil, err
			}
			logger.Logger(ctx).Warn("couldn't read a bill's PDF, using the email", "error", err)
			bill = model.BillNotice{Problem: billProblem(err)}
		}
		if bill.Problem != "" {
			if text, ok := billFromText(ctx, deps, budgetID, p.Message); ok {
				bill = text
			} else {
				bill.Biller = cmp.Or(bill.Biller, text.Biller)
			}
		}
		return saveBill(ctx, deps, j, budgetID, p.Message, bill)
	}
}

// noModel reports that a PDF wasn't read because no model could be asked.
func noModel(err error) bool {
	return errs.HasCode(err, errs.CodeAIModelUnreachable) || errs.HasCode(err, errs.CodeAIModelNotAllowed) ||
		errs.HasCode(err, errs.CodeAIProviderNotConfigured)
}

// billByRules reads a bill without a model seeing its PDF. Who it's from comes
// from the email. It is false unless that, the amount and the due date are all
// clear.
func billByRules(ctx context.Context, deps WorkerDeps, budgetID uuid.UUID, m model.ReceivedMessage) (model.BillNotice, bool) {
	for _, f := range billFiles(m) {
		pdf, err := deps.Bills.File(ctx, f)
		if err != nil {
			return model.BillNotice{}, false
		}
		_, text, err := deps.Bills.Pages.BillPages(ctx, pdf)
		if err != nil {
			continue
		}
		bill := billread.FromText(text)
		if bill.Amount <= 0 || bill.DueDate == "" {
			continue
		}
		email, _ := billFromText(ctx, deps, budgetID, m)
		bill.Biller, bill.Autopay = email.Biller, email.Autopay
		bill = checkBill(bill, text)
		return bill, bill.Problem == ""
	}
	return model.BillNotice{}, false
}

func readBillPDF(ctx context.Context, deps BillDeps, budgetID uuid.UUID, files []model.MailFileRequest) (model.BillNotice, error) {
	reader, err := deps.Reader(ctx, budgetID)
	if err != nil {
		return model.BillNotice{}, err
	}
	var first model.BillNotice
	var failed error
	for _, f := range files {
		pdf, err := deps.File(ctx, f)
		if err != nil {
			return model.BillNotice{}, err
		}
		pages, text, err := deps.Pages.BillPages(ctx, pdf)
		if err != nil {
			failed = cmpErr(failed, err)
			continue // another file may be the bill
		}
		bill, err := reader.ReadBill(llmusage.WithPurpose(ctx, model.LLMPurposeReceiptRead), pages, text)
		if err != nil {
			return bill, err
		}
		if bill = checkBill(bill, text); bill.Problem == "" {
			return bill, nil
		}
		if first.Problem == "" {
			first = bill
		}
	}
	if first.Problem != "" {
		return first, nil
	}
	return first, cmpErr(failed, errs.New(errs.CodeInvalidArgument, "This email's PDF couldn't be read."))
}

func cmpErr(a, b error) error {
	if a != nil {
		return a
	}
	return b
}

// billFromText reads the email itself. It is false when that isn't enough.
func billFromText(ctx context.Context, deps WorkerDeps, budgetID uuid.UUID, m model.ReceivedMessage) (model.BillNotice, bool) {
	extractor, err := deps.Pipeline.Extract(ctx, budgetID)
	if err != nil {
		return model.BillNotice{}, false
	}
	msg := toPortMessage(m)
	bill, err := extractor.ExtractBill(llmusage.WithPurpose(ctx, model.LLMPurposePipelineExtract), msg)
	if err != nil {
		return model.BillNotice{}, false
	}
	bill = checkBill(bill, msg.Text())
	return bill, bill.Problem == ""
}

// checkBill keeps only what text, where the bill was read from, really says,
// and says what is missing. A scanned PDF has no text to check against.
func checkBill(n model.BillNotice, text string) model.BillNotice {
	if text != "" {
		if !statesAmount(text, n.Amount) {
			n.Amount = 0
		}
		if n.Connection != "" && !strings.Contains(billread.Compact(text), n.Connection) {
			n.Connection = ""
		}
	}
	var missing []string
	if n.Biller == "" {
		missing = append(missing, "who it's from")
	}
	if n.Amount <= 0 {
		missing = append(missing, "the amount")
	}
	if n.DueDate == "" {
		missing = append(missing, "the due date")
	}
	if len(missing) > 0 {
		last := len(missing) - 1
		list := missing[last]
		if last > 0 {
			list = strings.Join(missing[:last], ", ") + " and " + list
		}
		n.Problem = "Couldn't read " + list + ". Fill it in from the bill."
	}
	return n
}

// billProblem says why a PDF couldn't be read, in words for the user.
func billProblem(err error) string {
	var e *errs.Error
	if errors.As(err, &e) && e.Code == errs.CodeInvalidArgument {
		return e.Message
	}
	if errs.HasCode(err, errs.CodeAIProviderNotConfigured) || errs.HasCode(err, errs.CodeAIModelNotAllowed) {
		return "No AI model is set up to read this bill's PDF. Add one that can see pictures in Settings → AI, or fill it in here."
	}
	return "This bill's PDF couldn't be downloaded or read. Fill it in from the email."
}

// textBill settles what a message without a PDF asks for. ok is false when
// there is nothing to show.
func textBill(kind model.InboundMessageType, m model.ReceivedMessage, n model.BillNotice) (_ model.BillNotice, ok bool) {
	text := ""
	if m.Source == model.MessageSourceEmail {
		text = toPortMessage(m).Text()
	}
	n = checkBill(n, text)
	switch {
	case kind == model.PaymentFailedMessageType:
		// It was due about when the bank said so.
		if n.DueDate == "" && !m.ReceivedAt.IsZero() {
			n.DueDate = m.ReceivedAt.Format(time.DateOnly)
		}
		n.Problem = failedPayment
		return n, n.Biller != "" || n.Amount > 0
	case n.Problem == "":
		return n, true
	case kind == model.MandateMessageType, m.Source != model.MessageSourceEmail:
		return n, false
	}
	return n, n.Biller != "" || n.Amount > 0
}

// saveBill hands a bill to the API's upcoming bills and ends the message.
func saveBill(
	ctx context.Context, deps WorkerDeps, j *job.Job, budgetID uuid.UUID, m model.ReceivedMessage, bill model.BillNotice,
) (json.RawMessage, error) {
	if _, err := jobrunner.EnqueueNext(ctx, deps.Broker, j, model.JobTypeBillSave, model.QueuePennywise,
		m.IdempotencyKey(budgetID), model.BillSavePayload{Message: m, Bill: bill}); err != nil {
		return nil, err
	}
	reason := "a bill: added to upcoming bills"
	if bill.Problem != "" {
		reason = "a bill: waiting for you in upcoming bills"
	}
	return finish(ctx, deps, j, budgetID, m, model.MessageOutcomeBill, reason, bill)
}
