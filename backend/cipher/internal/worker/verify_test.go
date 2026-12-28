package worker

import (
	"context"
	"testing"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

type resultVerifier struct{ res ports.VerifyResult }

func (f resultVerifier) Verify(context.Context, ports.Message, ports.ExtractedEntities) (ports.VerifyResult, error) {
	return f.res, nil
}

func TestVerifyAddsToTheDetails(t *testing.T) {
	read := model.MessageEntities{Amount: 10, Date: readEntities.Date}
	tests := []struct {
		name string
		read model.MessageEntities
		res  ports.VerifyResult
		want func(model.MessageEntities) bool
	}{
		{
			"what it read", read,
			ports.VerifyResult{Channel: "UPI", VPA: "shop@oksbi", Ref: "900000000001", Account: "1111"},
			func(e model.MessageEntities) bool {
				return e.Channel == "UPI" && e.VPA == "shop@oksbi" && e.Ref == "900000000001" && e.Account == "1111"
			},
		},
		{
			"but keeps an extracted account", model.MessageEntities{Account: "1111"},
			ports.VerifyResult{Account: "2222"},
			func(e model.MessageEntities) bool { return e.Account == "1111" },
		},
		{
			"its score and model", read,
			ports.VerifyResult{Model: "jev"},
			func(e model.MessageEntities) bool {
				return e.VerifiedConfidence != nil && *e.VerifiedConfidence == 0.99 && e.VerifiedBy == "jev"
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.res.Valid, tt.res.Confidence = true, 0.99
			deps := MessageDeps{Pipeline: fakePipeline{verifier: resultVerifier{tt.res}}}
			got := runStep(t, messageVerify, deps, model.MessageEntitiesPayload{Message: testMessage, Entities: tt.read})
			if e := decode[model.MessageEntitiesPayload](t, got[0].payload).Entities; !tt.want(e) {
				t.Fatalf("entities %+v", e)
			}
		})
	}
}

func TestVerifyParks(t *testing.T) {
	date := time.Date(2026, 10, 7, 0, 0, 0, 0, time.UTC)
	complete := model.MessageEntities{Account: "1111", Merchant: "Shop", Amount: 10, Date: date}
	tests := []struct {
		name       string
		park       bool
		res        ports.VerifyResult
		entities   model.MessageEntities
		wantResume bool
	}{
		{"details don't match, parking off", false, ports.VerifyResult{Confidence: 0.2}, complete, true},
		{"unsure match", true, ports.VerifyResult{Valid: true, Confidence: 0.6}, complete, true},
		{"nothing to continue with: no amount", false, ports.VerifyResult{}, model.MessageEntities{Account: "1111", Date: date}, false},
		{"nothing to continue with: no date", false, ports.VerifyResult{}, model.MessageEntities{Account: "1111", Amount: 10}, false},
		{"nothing to continue with: no account", false, ports.VerifyResult{}, model.MessageEntities{Amount: 10, Date: date}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			deps := MessageDeps{ParkLowConfidence: tt.park, Pipeline: fakePipeline{verifier: resultVerifier{tt.res}}}
			got := runStep(t, messageVerify, deps, model.MessageEntitiesPayload{Message: testMessage, Entities: tt.entities})
			report := decodeReport(t, got[0].payload)
			if report.Outcome != model.MessageOutcomeNeedsReview || report.Review == nil || report.Reason == "" {
				t.Fatalf("report %+v", report)
			}
			if report.Review.Step != "verify" || report.Review.Entities == nil || len(report.Review.Unsure) == 0 {
				t.Fatalf("review %+v", report.Review)
			}
			if got := report.Review.Resume != nil; got != tt.wantResume {
				t.Fatalf("resume = %v, want %v", got, tt.wantResume)
			}
			if tt.wantResume && report.Review.Resume.JobType != model.JobTypeMessageLookup {
				t.Fatalf("resume %+v", report.Review.Resume)
			}
		})
	}
}

func TestVerifyLowConfidenceOnlyLogsUntilParkingIsOn(t *testing.T) {
	deps := MessageDeps{Pipeline: fakePipeline{verifier: resultVerifier{ports.VerifyResult{Valid: true, Confidence: 0.6}}}}
	got := runStep(t, messageVerify, deps, model.MessageEntitiesPayload{Message: testMessage})
	if got[0].jobType != model.JobTypeMessageLookup {
		t.Fatalf("queued %s", got[0].jobType)
	}
}
