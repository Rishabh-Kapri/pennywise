package llmAdapter

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/agent/llm"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/otelSDK"
	sharedUtils "github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils/narration"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestLooksLikePerson(t *testing.T) {
	for _, tc := range []struct {
		merchant, vpa string
		want          bool
	}{
		{"SURESH KUMAR", "", true},
		{"Mr. Ramesh K", "", true},
		{"SURESH KUMAR", "q904237589@ybl", true},
		{"", "9876543210@ybl", true},
		{"Q904237589@YBL", "", true}, // a UPI source's merchant is its VPA
		{"SHARMA MEDICAL STORE", "", false},
		{"RELIANCE RETAIL LTD", "", false},
		{"SURESH KUMAR", "paytmqr281005@paytm", false},
		{"", "swiggy@icici", false},
		{"STORE 24", "", false},
		{"ONE TWO THREE FOUR FIVE", "", false},
		{"", "", false},
	} {
		require.Equal(t, tc.want, looksLikePerson(tc.merchant, tc.vpa), "%q %q", tc.merchant, tc.vpa)
	}
}

func clockAt(h, m int) *time.Time {
	at := time.Date(2026, 11, 10, h, m, 0, 0, narration.BankZone)
	return &at
}

func TestClockOfABareDateIsUnknown(t *testing.T) {
	require.Nil(t, clockOf(time.Time{}))
	require.Nil(t, clockOf(time.Date(2026, 11, 10, 0, 0, 0, 0, time.UTC)))
	require.Nil(t, clockOf(*clockAt(0, 0)))
	require.Equal(t, 9*time.Hour+30*time.Minute, *clockOf(*clockAt(9, 30)))
	require.True(t, closeInTime(23*time.Hour, time.Hour), "either side of midnight")
}

type pastPayments struct {
	rows    []sharedModel.PastPayment
	err     error
	queries []sharedModel.PastPaymentQuery
}

func (p *pastPayments) PastUPIPayments(_ context.Context, q sharedModel.PastPaymentQuery) ([]sharedModel.PastPayment, error) {
	p.queries = append(p.queries, q)
	return p.rows, p.err
}

var rideHistory = []sharedModel.PastPayment{
	{Merchant: "RAJU SINGH", PayeeName: "Cabs", CategoryName: "✈️ Travel - LT", OccurredAt: clockAt(9, 0)},
	{Merchant: "AMIT", PayeeName: "Cabs", CategoryName: "✈️ Travel - LT", OccurredAt: clockAt(19, 0)},
	{Merchant: "VIJAY", PayeeName: "Chemist", CategoryName: "💊 Meds"},
	{Merchant: "SWIGGY", PayeeName: "Swiggy", CategoryName: "💊 Meds"},             // named after the merchant
	{Merchant: "SHARMA STORE", PayeeName: "Groceries", CategoryName: "💊 Meds"},    // a business
	{Merchant: "MOHAN", PayeeName: "Someone", CategoryName: "Uncategorized"},      // not offered
	{Merchant: "SWIGGY@YBL", PayeeName: "Swiggy", CategoryName: "✈️ Travel - LT"}, // by VPA
}

const driverReply = `{"merchantName":"Suresh Kumar","businessType":"a person","suggestedTag":"Travel - LT","confidence":95}`

// predictUPI predicts one payment with past, and returns the user message sent.
func predictUPI(t *testing.T, past *pastPayments, e ports.ExtractedEntities, reply string) (ports.PredictionResult, string) {
	t.Helper()
	tel, err := otelSDK.NewTelemetry(context.Background(), otelSDK.Config{ServiceName: "cipher-test", OtelSdkDisabled: true})
	require.NoError(t, err)
	model := &scriptedLLM{replies: []string{reply}}
	a := NewLLMAdapter(Config{
		Client: llm.NewObservedLLM(model, tel, "test"), Provider: "ollama", Model: "m",
		Categories: categoryRepo{categories: budgetCategories}, History: past, CallTimeout: time.Minute,
	})
	res, err := a.Predict(sharedUtils.WithBudgetID(context.Background(), uuid.New()), ports.Message{Body: "paid"}, e)
	require.NoError(t, err)
	return res, model.requests[0].Messages[1].Content[0].Text
}

func TestPredictShowsWhatPaymentsToPeopleWereFor(t *testing.T) {
	past := &pastPayments{rows: rideHistory}
	res, user := predictUPI(t, past, ports.ExtractedEntities{
		Merchant: "SURESH KUMAR", Amount: -200, Channel: "UPI", Direction: "debit", Timestamp: *clockAt(9, 40),
	}, driverReply)
	require.Contains(t, user, "Of the user's last 3 UPI payments to people for a similar amount:")
	require.Contains(t, user, "1. 2 went to \"Cabs\", category \"Travel - LT\" (1 at about this time of day)\n2. 1 went to \"Chemist\", category \"Meds\"\n")
	for _, left := range []string{"Swiggy", "Groceries", "Someone"} {
		require.NotContains(t, user, left)
	}
	require.Equal(t, 100.0, past.queries[0].MinAmount)
	require.Equal(t, 300.0, past.queries[0].MaxAmount)
	require.Equal(t, "Cabs", res.PayeeName)
	require.Equal(t, "✈️ Travel - LT", res.CategoryName)
	require.Equal(t, historyMaxConfidence, res.Confidence, "not learned before a person approves")
}

func TestHistoryPayeeOnlyForAPersonInItsCategory(t *testing.T) {
	person := ports.ExtractedEntities{Merchant: "APOLLO", Amount: 200, Channel: "UPI", Direction: "debit"}
	for name, tc := range map[string]struct{ reply, payee string }{
		"a business keeps its name": {
			`{"merchantName":"Apollo","businessType":"pharmacy","suggestedTag":"Meds","confidence":95}`, "Apollo"},
		"a person in another group's category": {
			`{"merchantName":"Vijay","businessType":"an individual","suggestedTag":"Meds","confidence":95}`, "Chemist"},
	} {
		t.Run(name, func(t *testing.T) {
			res, _ := predictUPI(t, &pastPayments{rows: rideHistory}, person, tc.reply)
			require.Equal(t, tc.payee, res.PayeeName)
		})
	}
	// A category the history doesn't have leaves the prediction alone.
	res, _ := predictUPI(t, &pastPayments{rows: rideHistory[:2]}, person,
		`{"merchantName":"Vijay","businessType":"a person","suggestedTag":"Meds","confidence":95}`)
	require.Equal(t, "Vijay", res.PayeeName)
	require.InDelta(t, 0.95, res.Confidence, 1e-9)
}

func TestPredictLeavesHistoryOut(t *testing.T) {
	person := ports.ExtractedEntities{Merchant: "SURESH KUMAR", Amount: 200, Channel: "UPI", Direction: "debit"}
	card, credit, shop := person, person, person
	card.Channel = "CARD"
	credit.Direction = "credit"
	shop.Merchant = "SHARMA STORE"
	for name, e := range map[string]ports.ExtractedEntities{"card": card, "money in": credit, "a business": shop} {
		t.Run(name, func(t *testing.T) {
			past := &pastPayments{rows: rideHistory}
			res, user := predictUPI(t, past, e, driverReply)
			require.NotContains(t, user, "PAYEE HISTORY")
			require.Empty(t, past.queries)
			require.InDelta(t, 0.95, res.Confidence, 1e-9)
		})
	}
	t.Run("it can't be loaded", func(t *testing.T) {
		_, user := predictUPI(t, &pastPayments{err: errors.New("down")}, person, driverReply)
		require.NotContains(t, user, "PAYEE HISTORY")
	})
}
