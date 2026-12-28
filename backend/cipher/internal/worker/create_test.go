package worker

import (
	"strings"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

func TestCreatePayloadCarriesTheReadableText(t *testing.T) {
	msg := model.ReceivedMessage{Source: "email", Body: "<p>Rs.120 debited.</p><p>Call us.</p>"}
	got := runStep(t, messageLookup, MessageDeps{Pipeline: fakePipeline{memory: fakeMemory{found: true}}},
		model.MessageEntitiesPayload{Message: msg, Verdict: debitVerdict, Entities: readEntities})
	p := decode[model.TransactionCreatePayload](t, got[0].payload)
	if !strings.Contains(p.DisplayText, "\n") || p.Source == nil || p.Source.Kind != "EMAIL" {
		t.Fatalf("payload %+v", p)
	}
}

// K9: with verify off, a read without an amount or date is parked, not booked
// as 0 or on 0001-01-01.
func TestMissingAmountOrDateParks(t *testing.T) {
	for name, e := range map[string]model.MessageEntities{
		"no amount": {Merchant: "Cafe", Date: readEntities.Date},
		"no date":   {Merchant: "Cafe", Amount: 120},
	} {
		deps := MessageDeps{Pipeline: fakePipeline{memory: fakeMemory{found: true}}}
		got := runStep(t, messageLookup, deps, model.MessageEntitiesPayload{Message: testMessage, Verdict: debitVerdict, Entities: e})
		if len(got) != 1 || got[0].jobType != model.JobTypePipelineReport ||
			decodeReport(t, got[0].payload).Outcome != model.MessageOutcomeNeedsReview {
			t.Fatalf("%s: queued %+v", name, got)
		}
	}
}

// K10: with no direction, the amount's sign would decide, and a debit read as
// positive would be booked as money in.
func TestUnknownDirectionParks(t *testing.T) {
	deps := MessageDeps{Pipeline: fakePipeline{memory: fakeMemory{found: true}}}
	got := runStep(t, messageLookup, deps, model.MessageEntitiesPayload{Message: testMessage, Entities: readEntities})
	if len(got) != 1 || got[0].jobType != model.JobTypePipelineReport {
		t.Fatalf("queued %+v", got)
	}
}

func TestEmailEvidenceBeforeBooking(t *testing.T) {
	for _, tc := range []struct {
		body   string
		amount float64
		want   string
	}{
		{"Rs. 3,599.00 debited on card XX4432", -3599, model.JobTypeTransactionCreate},
		{"INR 1,23,456.50 on card 4432", 123456.5, model.JobTypeTransactionCreate},
		{"Payment on card 4432", 4432, model.JobTypePipelineReport},
		{"Rs. 4432 on card 4432", 4432, model.JobTypeTransactionCreate},
		{"Rs. 13599.00 debited on card 4432", 3599, model.JobTypePipelineReport},
		{"Rs. 3599.50 debited on card 4432", 3599, model.JobTypePipelineReport},
		{"Rs. 3599.00 debited on card 1234", 3599, model.JobTypePipelineReport},
	} {
		msg := testMessage
		msg.Body, msg.SenderVerified = tc.body, new(true)
		e := readEntities
		e.Account = "XX4432"
		e.Amount = tc.amount
		deps := MessageDeps{Pipeline: fakePipeline{predictor: fakePredictor{category: "Food"}}}
		got := runStep(t, messagePredict, deps, model.MessageEntitiesPayload{Message: msg, Entities: e, Verdict: debitVerdict})
		if len(got) != 1 || got[0].jobType != tc.want {
			t.Fatalf("unexpected routing for %s", tc.body)
		}
		if tc.want == model.JobTypePipelineReport {
			r := decodeReport(t, got[0].payload)
			if r.Review == nil || r.Review.Reason != model.ReviewReasonUnverified || r.Review.Draft == nil || r.Review.Resume != nil {
				t.Fatal("expected manual review with draft")
			}
		}
	}
}
