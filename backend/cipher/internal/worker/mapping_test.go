package worker

import (
	"strings"
	"testing"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/jobrunner"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

func TestToPortMessageTurnsEmailHTMLIntoText(t *testing.T) {
	got := toPortMessage(model.ReceivedMessage{Source: "email", Body: "<html><body><p>Rs. 450 debited</p></body></html>"})
	if got.Body != "Rs. 450 debited" {
		t.Fatalf("email body = %q", got.Body)
	}
	sms := toPortMessage(model.ReceivedMessage{Source: "sms", Body: "a <b> c"})
	if sms.Body != "a <b> c" {
		t.Fatalf("sms body = %q", sms.Body)
	}
}

func TestMessageSourceComesFromEntities(t *testing.T) {
	msg := model.ReceivedMessage{Source: "sms", Body: "any wording at all"}
	when := time.Date(2026, 10, 7, 10, 30, 0, 0, time.UTC)
	got := messageSource(msg, model.MessageEntities{
		Account: "XX1234 5678", Merchant: "Blue Tokai", Amount: -450.5, Date: when, Currency: "inr",
		Channel: "UPI", VPA: "shop@oksbi", Ref: "900000000001",
	}, model.MessageVerdict{Type: "debit"})

	if got.Kind != "SMS" || got.Text != msg.Body || got.Channel != "UPI" || got.Merchant != "SHOP@OKSBI" ||
		got.VPA != "shop@oksbi" || got.Ref != "900000000001" || got.AccountHint != "5678" ||
		got.Direction != "DEBIT" || got.Amount != "450.50" || got.Currency != "INR" {
		t.Fatalf("source %+v", got)
	}
	if got.OccurredOn == nil || got.OccurredAt == nil {
		t.Fatalf("dates %v %v", got.OccurredOn, got.OccurredAt)
	}
}

func TestMessageSourceLeavesUnknownsBlank(t *testing.T) {
	got := messageSource(model.ReceivedMessage{Source: "api", Body: "text"}, model.MessageEntities{
		Merchant: "Shop", Currency: "dollars", Date: time.Date(2026, 10, 7, 0, 0, 0, 0, time.UTC),
	}, model.MessageVerdict{Type: "none"})
	if got.Kind != "" || got.Channel != "" || got.Direction != "" || got.Amount != "" || got.Currency != "" || got.OccurredAt != nil {
		t.Fatalf("source %+v", got)
	}
}

func TestDisplayTextKeepsLineBreaks(t *testing.T) {
	msg := model.ReceivedMessage{Source: "email", Body: "<p>Rs.10 debited.</p><p>Call us.</p>"}
	if got := displayText(msg); !strings.Contains(got, "\n") || strings.Contains(got, "<p>") {
		t.Fatalf("display text %q", got)
	}
	if got := plainBody(msg); strings.Contains(got, "\n") {
		t.Fatalf("hash text changed: %q", got)
	}
}

func TestMessageSourceReadsTheClockInTheBanksZone(t *testing.T) {
	// Extract keeps "20:41:11" from the message as 20:41:11 UTC.
	stated := time.Date(2026, 11, 10, 20, 41, 11, 0, time.UTC)
	got := messageSource(model.ReceivedMessage{Source: "sms"}, model.MessageEntities{Date: stated}, model.MessageVerdict{})
	want := time.Date(2026, 11, 10, 15, 11, 11, 0, time.UTC) // 20:41:11 IST
	if got.OccurredAt == nil || !got.OccurredAt.Equal(want) {
		t.Fatalf("occurred at %v, want %v", got.OccurredAt, want)
	}
	if got.OccurredOn == nil || got.OccurredOn.Format(time.DateOnly) != "2026-11-10" {
		t.Fatalf("occurred on %v", got.OccurredOn)
	}
}

func TestCurrency(t *testing.T) {
	for raw, want := range map[string]string{"Rs": "INR", "Rs.": "INR", "₹": "INR", "inr": "INR", " usd ": "USD", "dollars": "", "": ""} {
		if got := currency(raw); got != want {
			t.Errorf("currency(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestModelNamesReachThePrediction(t *testing.T) {
	sure := 0.9
	verdict := toModelVerdict(ports.TxnVerdict{Usage: &ports.Usage{Model: "jev"}})
	prediction := toModelPrediction(ports.PredictionResult{PayeeConfidence: &sure, Reasoning: "r", Model: "haiku"}, model.MessagePredictionPredictor)
	if verdict.Model != "jev" || prediction.Model != "haiku" || prediction.Reasoning != "r" || *prediction.PayeeConfidence != 0.9 {
		t.Fatalf("verdict %+v, prediction %+v", verdict, prediction)
	}
}

func TestPredictionSource(t *testing.T) {
	payload := model.MessageEntitiesPayload{Message: testMessage, Verdict: debitVerdict, Entities: readEntities}
	for name, tc := range map[string]struct {
		handler  func(MessageDeps) jobrunner.HandlerFunc
		pipeline fakePipeline
		want     model.MessagePredictionSource
	}{
		"memory":    {messageLookup, fakePipeline{memory: fakeMemory{found: true}}, model.MessagePredictionMemory},
		"predictor": {messagePredict, fakePipeline{predictor: fakePredictor{category: "Food"}}, model.MessagePredictionPredictor},
	} {
		t.Run(name, func(t *testing.T) {
			got := runStep(t, tc.handler, MessageDeps{Pipeline: tc.pipeline}, payload)
			p := decode[model.TransactionCreatePayload](t, got[0].payload)
			if p.Prediction.Source != tc.want || p.Prediction.CategoryName != "Food" {
				t.Fatalf("%+v", p.Prediction)
			}
		})
	}
}
