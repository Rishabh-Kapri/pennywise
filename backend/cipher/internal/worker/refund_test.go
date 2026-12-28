package worker

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

const cancelled = "Your ticket with PNR 4400112233 is cancelled. Of Rs. 2,000.00 paid, Rs. 1,840.50 will be refunded in 5-7 working days."

func refundEmail() model.ReceivedMessage {
	m := testMessage
	m.Subject, m.Body, m.SenderVerified = "Cancel Ticket", cancelled, new(true)
	m.ReceivedAt = time.Date(2026, 12, 24, 20, 0, 0, 0, time.UTC) // already Friday in India
	return m
}

func TestARefundMessageIsAskedAbout(t *testing.T) {
	run := func(m model.ReceivedMessage, verdict ports.TxnVerdict, read model.RefundRead) *fakeBroker {
		t.Helper()
		b := &fakeBroker{}
		deps := MessageDeps{Broker: b, Pipeline: fakePipeline{checker: &fakeChecker{verdict: verdict}, extractor: fakeExtractor{refund: read}}}
		j, _ := newJob(t, m)
		_, err := messageReceived(deps)(context.Background(), j)
		require.NoError(t, err)
		require.Len(t, b.got, 1)
		if b.got[0].jobType != model.JobTypeMessageExtract {
			return b
		}
		var p model.MessageExtractPayload
		require.NoError(t, json.Unmarshal(b.got[0].payload, &p))
		b.got = nil
		j, _ = newJob(t, p)
		_, err = messageExtract(deps)(context.Background(), j)
		require.NoError(t, err)
		return b
	}
	refund := ports.TxnVerdict{MessageType: ports.RefundMessageType}
	read := model.RefundRead{Party: "Railbook", Amount: 1840.5, Reference: "4400112233", Currency: "Rs.", Days: 7, Working: true}

	b := run(refundEmail(), refund, read)
	require.Len(t, b.got, 2)
	require.Equal(t, model.JobTypeRefundSave, b.got[0].jobType)
	require.Equal(t, model.MessageOutcomeRefund, decodeReport(t, b.got[1].payload).Outcome)
	var saved model.RefundSavePayload
	require.NoError(t, json.Unmarshal(b.got[0].payload, &saved))
	require.Equal(t, "2027-01-05", saved.Refund.DueDate, "seven working days after Friday 25 December")

	unclear := read
	unclear.Amount = 1900 // not in the message
	for _, b := range []*fakeBroker{
		run(refundEmail(), refund, unclear),
		run(func() model.ReceivedMessage { m := refundEmail(); m.SenderVerified = new(false); return m }(), refund, read),
	} {
		require.Len(t, b.got, 1)
		require.Equal(t, model.MessageOutcomeNotTransaction, decodeReport(t, b.got[0].payload).Outcome)
	}
	// The bank's own credit alert is still a transaction.
	b = run(refundEmail(), ports.TxnVerdict{MessageType: ports.TransactionMessageType, IsTransaction: true}, read)
	require.Equal(t, model.JobTypeMessageVerify, b.got[0].jobType)
}

func TestCheckRefund(t *testing.T) {
	received := time.Date(2026, 12, 24, 6, 0, 0, 0, time.UTC)
	good := model.RefundRead{Party: "Railbook", Amount: 1840.5}
	for name, c := range map[string]struct {
		change  func(*model.RefundRead)
		want    model.RefundRead
		problem string
	}{
		"plain":                      {func(*model.RefundRead) {}, good, ""},
		"days that aren't stated":    {func(r *model.RefundRead) { r.Days = 9 }, good, ""},
		"a number it doesn't state":  {func(r *model.RefundRead) { r.Reference = "4400112234" }, good, ""},
		"the day it was cancelled":   {func(r *model.RefundRead) { r.DueDate = "2026-12-20" }, good, ""},
		"calendar days":              {func(r *model.RefundRead) { r.Days = 7 }, model.RefundRead{Party: "Railbook", Amount: 1840.5, Days: 7, DueDate: "2026-12-31"}, ""},
		"a printed date wins":        {func(r *model.RefundRead) { r.Days, r.DueDate = 7, "2027-01-02" }, model.RefundRead{Party: "Railbook", Amount: 1840.5, Days: 7, DueDate: "2027-01-02"}, ""},
		"dollars":                    {func(r *model.RefundRead) { r.Currency = "USD" }, model.RefundRead{Party: "Railbook", Amount: 1840.5, Currency: "USD"}, "a refund in another currency (USD)"},
		"to the shop's wallet":       {func(r *model.RefundRead) { r.StoreCredit = true }, model.RefundRead{Party: "Railbook", Amount: 1840.5, StoreCredit: true}, "a refund to the shop's own wallet, so no bank account will see it"},
		"an amount it doesn't state": {func(r *model.RefundRead) { r.Amount = 5 }, model.RefundRead{Party: "Railbook"}, "a refund, but it doesn't clearly say how much"},
		"nobody named":               {func(r *model.RefundRead) { r.Party = "" }, model.RefundRead{Amount: 1840.5}, "a refund, but it doesn't clearly say who from"},
	} {
		r := good
		c.change(&r)
		got, problem := checkRefund(r, "Rs. 1,840.50 will be refunded within 7 days. PNR 4400112233", received)
		require.Equal(t, c.problem, problem, name)
		require.Equal(t, c.want, got, name)
	}
}
