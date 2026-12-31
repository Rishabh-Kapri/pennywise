package llmAdapter

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/llm"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/otelSDK"
	sharedUtils "github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

func TestIdentifyFile(t *testing.T) {
	tel, err := otelSDK.NewTelemetry(context.Background(), otelSDK.Config{ServiceName: "cipher-test", OtelSdkDisabled: true})
	require.NoError(t, err)
	model := &scriptedLLM{replies: []string{`{"why":"lists a month of payments","kind":"statement"}`, `{"why":"a shop","kind":"receipt"}`, `{"why":"?","kind":"invoice"}`}}
	a := NewLLMAdapter(Config{Client: llm.NewObservedLLM(model, tel, "test"), Provider: "ollama", Model: "m", CallTimeout: time.Minute})

	got, err := a.IdentifyFile(context.Background(), "Opening balance 1,000", nil)
	require.NoError(t, err)
	require.Equal(t, ports.FileVerdict{Kind: ports.FileStatement, Why: "lists a month of payments"}, got)
	asked := model.requests[0].Messages[1]
	require.Contains(t, asked.Content[0].Text, "Opening balance 1,000")
	require.Empty(t, asked.Images)

	got, err = a.IdentifyFile(context.Background(), "", []byte("jpeg"))
	require.NoError(t, err)
	require.Equal(t, ports.FileReceipt, got.Kind)
	require.Len(t, model.requests[1].Messages[1].Images, 1)

	_, err = a.IdentifyFile(context.Background(), "x", nil)
	require.Error(t, err, "a kind it wasn't offered")
}

// What someone looking on is told is what the prompt said.
func TestPredictTellsWhatItShowed(t *testing.T) {
	var seen ports.PastShown
	tel, err := otelSDK.NewTelemetry(context.Background(), otelSDK.Config{ServiceName: "cipher-test", OtelSdkDisabled: true})
	require.NoError(t, err)
	a := NewLLMAdapter(Config{
		Client: llm.NewObservedLLM(&scriptedLLM{replies: []string{driverReply}}, tel, "test"), Provider: "ollama", Model: "m",
		Categories: categoryRepo{categories: budgetCategories}, History: &pastPayments{rows: rideHistory}, CallTimeout: time.Minute,
	})
	ctx := ports.WithPastShown(sharedUtils.WithBudgetID(context.Background(), uuid.New()), func(p ports.PastShown) { seen = p })
	_, err = a.Predict(ctx, ports.Message{Body: "paid"}, ports.ExtractedEntities{
		Merchant: "SURESH KUMAR", Amount: -200, Channel: "UPI", Direction: "debit", Timestamp: *clockAt(9, 40),
	})
	require.NoError(t, err)
	require.Equal(t, ports.PastShown{From: 100, To: 300, Months: historyMonths, People: []ports.PeopleShown{
		{Payee: "Cabs", Category: "✈️ Travel - LT", Payments: 2, SameTime: 1}, {Payee: "Chemist", Category: "💊 Meds", Payments: 1},
	}}, seen)
}
