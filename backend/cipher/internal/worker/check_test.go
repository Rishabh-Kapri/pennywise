package worker

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/pipeline"
)

func TestCheckParksLowConfidence(t *testing.T) {
	low := 0.55
	for name, isTransaction := range map[string]bool{"unsure yes": true, "unsure no": false} {
		t.Run(name, func(t *testing.T) {
			b := &fakeBroker{}
			checker := &fakeChecker{verdict: ports.TxnVerdict{IsTransaction: isTransaction, Type: "debit", Confidence: &low}}
			deps := MessageDeps{Broker: b, ParkLowConfidence: true, Pipeline: fakePipeline{checker: checker}}
			j, budget := newJob(t, testMessage)

			if _, err := messageReceived(deps)(context.Background(), j); err != nil {
				t.Fatal(err)
			}
			if len(b.got) != 1 || b.got[0].jobType != model.JobTypePipelineReport || b.got[0].queue != model.QueuePennywise {
				t.Fatalf("queued %+v", b.got)
			}
			report := decodeReport(t, b.got[0].payload)
			if report.Outcome != model.MessageOutcomeNeedsReview || report.Review == nil || report.Review.Step != "check" {
				t.Fatalf("report %+v", report)
			}

			resume := report.Review.Resume
			if resume == nil || resume.JobType != model.JobTypeMessageExtract || resume.Queue != model.QueueCipher {
				t.Fatalf("resume %+v", resume)
			}
			if resume.IdempotencyKey == testMessage.IdempotencyKey(budget) {
				t.Fatal("the resumed run shares keys with the parked one, so its report would be dropped")
			}
			payload := decode[model.MessageExtractPayload](t, resume.Payload)
			if !payload.Verdict.IsTransaction || payload.Message.IdempotencyKey(budget) != resume.IdempotencyKey {
				t.Fatalf("resume payload %+v", payload)
			}
		})
	}
}

func TestCheckConfidenceGate(t *testing.T) {
	low, high := 0.55, 0.95
	tests := []struct {
		name          string
		park          bool
		isTransaction bool
		confidence    *float64
		want          string
	}{
		{"logged only until parking is on", false, true, &low, model.JobTypeMessageExtract},
		{"confident yes", true, true, &high, model.JobTypeMessageExtract},
		{"confident no", true, false, &high, model.JobTypePipelineReport},
		{"a no without a score ends the message", true, false, nil, model.JobTypePipelineReport},
		{"a yes without a score goes on", true, true, nil, model.JobTypeMessageExtract},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checker := &fakeChecker{verdict: ports.TxnVerdict{IsTransaction: tt.isTransaction, Confidence: tt.confidence}}
			deps := MessageDeps{ParkLowConfidence: tt.park, Pipeline: fakePipeline{checker: checker}}
			got := runStep(t, messageReceived, deps, testMessage)
			if got[0].jobType != tt.want {
				t.Fatalf("queued %s, want %s", got[0].jobType, tt.want)
			}
			if got[0].jobType == model.JobTypePipelineReport &&
				decodeReport(t, got[0].payload).Outcome != model.MessageOutcomeNotTransaction {
				t.Fatalf("report %s", got[0].payload)
			}
		})
	}
}

func TestStatementEmailGoesToFetch(t *testing.T) {
	msg := statementMessage()
	msg.Attachments = append([]model.MessageAttachment{{ID: "a", FileName: "logo.png", MimeType: "image/png"}},
		msg.Attachments...)
	got := runStep(t, messageReceived, MessageDeps{Pipeline: readsStatement}, msg)
	if len(got) != 2 {
		t.Fatalf("enqueued %d jobs, want fetch + report: %+v", len(got), got)
	}
	fetch := got[0]
	if fetch.jobType != model.JobTypeStatementFetch || fetch.queue != model.QueueIngest {
		t.Errorf("first job = %s on %s", fetch.jobType, fetch.queue)
	}
	p := decode[model.StatementFetchPayload](t, fetch.payload)
	if len(p.Attachments) != 1 || p.Attachments[0].FileName != "statement.pdf" || p.MailAccount != msg.MailAccount {
		t.Errorf("fetch payload = %+v", p)
	}
	if outcome := decodeReport(t, got[1].payload).Outcome; outcome != model.MessageOutcomeStatement {
		t.Errorf("outcome = %s, want statement", outcome)
	}
}

func TestStatementEmailStepOff(t *testing.T) {
	msg := statementMessage()
	msg.SenderVerified = nil
	deps := MessageDeps{Pipeline: readsStatement, StatementSteps: fakeStatementPipeline{off: pipeline.StepStatementEmail}}
	got := runStep(t, messageReceived, deps, msg)
	if len(got) != 1 || got[0].jobType == model.JobTypeStatementFetch {
		t.Fatalf("want only the report, got %+v", got)
	}
	if outcome := decodeReport(t, got[0].payload).Outcome; outcome != model.MessageOutcomeStatement {
		t.Errorf("outcome = %s, want statement", outcome)
	}
}

func TestStatementNoticeWithoutPDF(t *testing.T) {
	msg := testMessage
	msg.MailAccount = "someone@example.com"
	got := runStep(t, messageReceived, MessageDeps{Pipeline: readsStatement}, msg)
	if len(got) != 1 || decodeReport(t, got[0].payload).Outcome != model.MessageOutcomeNotTransaction {
		t.Errorf("got %+v", got)
	}
}

func TestUnverifiedStatementNeverFetchesAttachments(t *testing.T) {
	for _, verified := range []*bool{nil, new(false)} {
		msg := statementMessage()
		msg.SenderVerified = verified
		got := runStep(t, messageReceived, MessageDeps{Pipeline: readsStatement}, msg)
		if len(got) != 1 || got[0].jobType != model.JobTypePipelineReport {
			t.Fatal("expected review only")
		}
		report := decodeReport(t, got[0].payload)
		if report.Review == nil || report.Review.Reason != model.ReviewReasonUnverifiedSender || report.Review.Resume != nil {
			t.Fatal("unexpected review")
		}
	}
}

// A failed build isn't a failed payment, whatever the model made of the blanks.
func TestAFailedPaymentHasToMentionOne(t *testing.T) {
	sure := 0.95
	for body, bill := range map[string]bool{
		"PR run failed: Validate. Some jobs were not successful. Failed in 13 minutes and 52 seconds": false,
		"Your autopay for Streamly could not be processed":                                            true,
		"We couldn't charge Rs. 512.40. It was declined":                                              true,
		"Your subscription payment failed":                                                            true,
	} {
		msg := testMessage
		msg.Subject, msg.Body, msg.SenderVerified = "", body, new(true)
		b := &fakeBroker{}
		j, _ := newJob(t, msg)
		checker := &fakeChecker{verdict: ports.TxnVerdict{MessageType: ports.PaymentFailedMessageType, Confidence: &sure}}
		if _, err := messageReceived(MessageDeps{Broker: b, Pipeline: fakePipeline{checker: checker}})(context.Background(), j); err != nil {
			t.Fatal(err)
		}
		if got := b.got[0].jobType == model.JobTypeMessageExtract; got != bill {
			t.Errorf("%q: read as a bill = %v", body, got)
		}
	}
}
