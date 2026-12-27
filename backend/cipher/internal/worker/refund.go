package worker

import (
	"cmp"
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/billread"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/llmusage"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/jobrunner"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/google/uuid"
)

// A shop saying it will send money back is not the money: the bank's own alert
// is. So a refund message never becomes a transaction. It is handed to the API,
// which asks whether to expect it.

// extractRefund reads a refund message and hands it to the API.
func extractRefund(
	ctx context.Context,
	deps WorkerDeps,
	j *job.Job,
	budgetID uuid.UUID,
	p model.MessageExtractPayload,
	extractor ports.ExtractTxn,
	failed func(error) (json.RawMessage, error),
) (json.RawMessage, error) {
	msg := toPortMessage(p.Message)
	read, err := extractor.ExtractRefund(llmusage.WithPurpose(ctx, model.LLMPurposePipelineExtract), msg)
	if err != nil {
		return failed(errs.Wrap(errs.CodeMessageExtractFailed, "read refund", err))
	}
	received := p.Message.ReceivedAt
	if received.IsZero() {
		received = j.CreatedAt
	}
	read, problem := checkRefund(read, msg.Text(), received)
	if problem != "" {
		return finish(ctx, deps, j, budgetID, p.Message, model.MessageOutcomeNotTransaction, problem, read)
	}
	if _, err := jobrunner.EnqueueNext(ctx, deps.Broker, j, model.JobTypeRefundSave, model.QueuePennywise,
		p.Message.IdempotencyKey(budgetID), model.RefundSavePayload{Message: p.Message, Refund: read}); err != nil {
		return nil, err
	}
	return finish(ctx, deps, j, budgetID, p.Message, model.MessageOutcomeRefund,
		"a refund on its way: confirm it under Money owed to me", read)
}

// checkRefund keeps only what text really says and works out the day the money
// should be here. problem says why there is nothing to ask about.
func checkRefund(r model.RefundRead, text string, received time.Time) (_ model.RefundRead, problem string) {
	if !statesAmount(text, r.Amount) {
		r.Amount = 0
	}
	if ref := billread.Compact(r.Reference); len(ref) < 4 || !strings.Contains(billread.Compact(text), ref) {
		r.Reference = ""
	}
	if !statesAmount(text, float64(r.Days)) {
		r.Days = 0
	}
	day := received.In(ist)
	if r.DueDate < day.Format(time.DateOnly) || r.DueDate > day.AddDate(0, 0, 120).Format(time.DateOnly) {
		r.DueDate = "" // the day of the order, or a misreading
	}
	if r.DueDate == "" && r.Days > 0 && r.Days <= 90 {
		r.DueDate = arrivesBy(day, r.Days, r.Working)
	}
	switch {
	case !rupeesOnly(r.Currency):
		return r, "a refund in another currency (" + r.Currency + ")"
	case r.StoreCredit:
		return r, "a refund to the shop's own wallet, so no bank account will see it"
	case r.Party == "" || r.Amount <= 0:
		return r, "a refund, but it doesn't clearly say " + cmp.Or(map[bool]string{true: "who from"}[r.Party == ""], "how much")
	}
	return r, ""
}

var ist = time.FixedZone("IST", 5*3600+1800)

// arrivesBy is days after from, skipping weekends when only working days count.
func arrivesBy(from time.Time, days int, working bool) string {
	for days > 0 {
		from = from.AddDate(0, 0, 1)
		if !working || from.Weekday() != time.Saturday && from.Weekday() != time.Sunday {
			days--
		}
	}
	return from.Format(time.DateOnly)
}

// rupeesOnly also takes a message that names no currency.
func rupeesOnly(currency string) bool {
	switch strings.Trim(strings.ToLower(currency), " ./-") {
	case "", "₹", "rs", "inr", "rupee", "rupees":
		return true
	}
	_, err := strconv.ParseFloat(currency, 64)
	return err == nil // a number in the wrong field says nothing about it
}
