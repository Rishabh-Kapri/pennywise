package worker

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/jobrunner"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/pipeline"
)

// The last attempt of a failing step parks the message with the error and a
// resume that runs the same step again, instead of leaving a dead job.
func TestPortFailureOnTheLastAttemptParks(t *testing.T) {
	boom := errors.New("boom")
	read := model.MessageEntities{Account: "HDFC 1234", Merchant: "Cafe", Amount: -120, Date: time.Date(2026, 11, 8, 0, 0, 0, 0, time.UTC)}
	entities := model.MessageEntitiesPayload{Message: testMessage, Entities: read}

	tests := []struct {
		name      string
		handler   func(MessageDeps) jobrunner.HandlerFunc
		pipeline  fakePipeline
		jobType   string
		payload   any
		step      pipeline.StepID
		withDraft bool
	}{
		{"check", messageReceived, fakePipeline{checker: &fakeChecker{err: boom}},
			model.JobTypeMessageReceived, testMessage, pipeline.StepCheck, false},
		{"extract", messageExtract, fakePipeline{extractor: fakeExtractor{err: boom}},
			model.JobTypeMessageExtract, model.MessageExtractPayload{Message: testMessage}, pipeline.StepExtract, false},
		{"verify", messageVerify, fakePipeline{verifier: fakeVerifier{err: boom}},
			model.JobTypeMessageVerify, entities, pipeline.StepVerify, true},
		{"lookup", messageLookup, fakePipeline{memory: fakeMemory{err: boom}},
			model.JobTypeMessageLookup, entities, pipeline.StepLookup, true},
		{"predict", messagePredict, fakePipeline{predictor: fakePredictor{err: boom}},
			model.JobTypeMessagePredict, entities, pipeline.StepPredict, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := &fakeBroker{}
			j, budget := newJob(t, tt.payload)
			j.Type, j.Attempt = tt.jobType, j.MaxAttempts

			if _, err := tt.handler(MessageDeps{Broker: b, Pipeline: tt.pipeline})(context.Background(), j); err != nil {
				t.Fatal(err)
			}
			if len(b.got) != 1 || b.got[0].jobType != model.JobTypePipelineReport {
				t.Fatalf("queued %+v", b.got)
			}
			report := decodeReport(t, b.got[0].payload)
			review := report.Review
			if report.Outcome != model.MessageOutcomeNeedsReview || review == nil ||
				review.Reason != model.ReviewReasonStepFailed || review.Step != string(tt.step) {
				t.Fatalf("report %+v", report)
			}
			if !strings.Contains(review.Error, "boom") || !strings.Contains(report.Reason, "failed 3 times") {
				t.Fatalf("error %q, reason %q", review.Error, report.Reason)
			}
			if review.Resume == nil || review.Resume.JobType != tt.jobType || review.Resume.Queue != model.QueueCipher {
				t.Fatalf("resume %+v", review.Resume)
			}
			if review.Resume.IdempotencyKey == testMessage.IdempotencyKey(budget) {
				t.Fatal("the resume must start a new run")
			}
			if (review.Draft != nil) != tt.withDraft {
				t.Fatalf("draft %+v", review.Draft)
			}
		})
	}
}

// A cancelled job (shutdown) isn't the step failing: the error goes back.
func TestCancelledLastAttemptIsNotParked(t *testing.T) {
	b := &fakeBroker{}
	j, _ := newJob(t, testMessage)
	j.Attempt = j.MaxAttempts
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := messageReceived(MessageDeps{Broker: b, Pipeline: fakePipeline{checker: &fakeChecker{err: context.Canceled}}})(ctx, j)
	if err == nil || len(b.got) != 0 {
		t.Fatalf("err %v, queued %d", err, len(b.got))
	}
}

func TestNoCategoryParksWithTheModelsPayee(t *testing.T) {
	read := model.MessageEntities{Account: "HDFC 1234", Merchant: "CAFE COFFEE", Amount: -120, Date: time.Date(2026, 11, 8, 0, 0, 0, 0, time.UTC)}
	got := runStep(t, messagePredict, MessageDeps{Pipeline: fakePipeline{predictor: fakePredictor{}}}, model.MessageEntitiesPayload{Message: testMessage, Entities: read})
	report := decodeReport(t, got[0].payload)
	review := report.Review
	if review == nil || review.Reason != model.ReviewReasonNoCategory || review.Step != string(pipeline.StepPredict) {
		t.Fatalf("report %+v", report)
	}
	if review.Suggestion == nil || review.Suggestion.PayeeName != "Cafe" || review.Resume != nil {
		t.Fatalf("review %+v", review)
	}
	if review.Draft == nil || review.Draft.Prediction.PayeeName != "Cafe" || review.Draft.Entities.Amount != -120 ||
		review.Draft.Source == nil || review.Text == "" {
		t.Fatalf("draft %+v", review.Draft)
	}
}
