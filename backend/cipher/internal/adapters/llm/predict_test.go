package llmAdapter

import (
	"context"
	"testing"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/llm"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/otelSDK"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	sharedUtils "github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// scriptedLLM answers each Chat with the next reply and keeps the requests.
type scriptedLLM struct {
	replies  []string
	requests []sharedModel.ChatRequest
}

func (s *scriptedLLM) Chat(_ context.Context, req sharedModel.ChatRequest, _ *string) (*sharedModel.ChatResponse, error) {
	s.requests = append(s.requests, req)
	reply := s.replies[len(s.requests)-1]
	return &sharedModel.ChatResponse{
		Message:    sharedModel.AgentMessage{Content: []sharedModel.ContentBlock{{Type: "text", Text: reply}}},
		StopReason: sharedModel.StopReasonEndTurn,
	}, nil
}

func (s *scriptedLLM) Stream(context.Context, sharedModel.ChatRequest, *string) <-chan sharedModel.StreamChunk {
	panic("not used")
}

// categoryRepo has the budget's categories; its trigram search finds nothing.
type categoryRepo struct {
	repository.CategoryRepository
	categories []sharedModel.CategorySimplified
}

func (c categoryRepo) GetAllSimplified(context.Context, uuid.UUID) ([]sharedModel.CategorySimplified, error) {
	return c.categories, nil
}

func (c categoryRepo) FindClosestSimplified(context.Context, uuid.UUID, string, int) ([]sharedModel.CategoryNameMatch, error) {
	return nil, nil
}

var budgetCategories = []sharedModel.CategorySimplified{
	{ID: uuid.New(), Name: "✈️ Travel - LT", Description: "flights and hotels"},
	{ID: uuid.New(), Name: "💊 Meds"},
	{ID: uuid.New(), Name: "Uncategorized"},
}

func predictWith(t *testing.T, provider string, replies ...string) (ports.PredictionResult, *scriptedLLM) {
	t.Helper()
	tel, err := otelSDK.NewTelemetry(context.Background(), otelSDK.Config{ServiceName: "cipher-test", OtelSdkDisabled: true})
	require.NoError(t, err)
	model := &scriptedLLM{replies: replies}
	a := NewLLMAdapter(Config{
		Client:      llm.NewObservedLLM(model, tel, "test"),
		Provider:    provider,
		Model:       "qwen3.5:9b",
		Categories:  categoryRepo{categories: budgetCategories},
		CallTimeout: time.Minute,
	})
	ctx := sharedUtils.WithBudgetID(context.Background(), uuid.New())
	res, err := a.Predict(ctx, ports.Message{Body: "Rs.6420 spent at INDIGO"}, ports.ExtractedEntities{Merchant: "INDIGO", Amount: -6420})
	require.NoError(t, err)
	return res, model
}

func TestPredictTakesACleanedName(t *testing.T) {
	res, model := predictWith(t, "ollama",
		`{"merchantName":"IndiGo","businessType":"airline","suggestedTag":"Travel - LT","confidence":80,"payeeConfidence":90}`)
	require.Equal(t, "✈️ Travel - LT", res.CategoryName)
	require.Equal(t, "IndiGo", res.PayeeName)
	require.Len(t, model.requests, 1)

	system := model.requests[0].Messages[0].Content[0].Text
	require.Contains(t, system, "- Travel - LT: flights and hotels")
	require.NotContains(t, system, "Uncategorized", "Uncategorized isn't offered")
	require.Equal(t, float32(predictTemperature), model.requests[0].Temperature)
}

func TestPredictAsksAgainWhenTheCategoryIsntTheBudgets(t *testing.T) {
	for name, first := range map[string]string{
		"blank":         `{"merchantName":"IndiGo","suggestedTag":"","confidence":0}`,
		"made up":       `{"merchantName":"IndiGo","suggestedTag":"Flights","confidence":40}`,
		"uncategorized": `{"merchantName":"IndiGo","suggestedTag":"Uncategorized","confidence":30}`,
	} {
		t.Run(name, func(t *testing.T) {
			res, model := predictWith(t, "ollama", first,
				`{"merchantName":"IndiGo","suggestedTag":"Travel - LT","confidence":55}`)
			require.Equal(t, "✈️ Travel - LT", res.CategoryName)
			require.InDelta(t, 0.55, res.Confidence, 1e-9)
			require.Len(t, model.requests, 2)

			again := model.requests[1].Messages
			require.Len(t, again, 4)
			require.Equal(t, sharedModel.RoleAssistant, again[2].Role)
			require.Equal(t, first, again[2].Content[0].Text)
			require.Contains(t, again[3].Content[0].Text, predictionRetryPrompt)
			require.Equal(t, float32(predictTemperature), model.requests[1].Temperature)
		})
	}
}

func TestPredictWithNoCategoryAfterAskingAgain(t *testing.T) {
	res, model := predictWith(t, "ollama",
		`{"merchantName":"IndiGo","suggestedTag":"Flights","confidence":40,"reasoning":"An airline."}`,
		`{"merchantName":"IndiGo","suggestedTag":"Air travel","confidence":40}`)
	require.Empty(t, res.CategoryName)
	require.Equal(t, "IndiGo", res.PayeeName)
	require.Equal(t, "An airline.", res.Reasoning, "the first reply is kept")
	require.Len(t, model.requests, 2)
}

// Cloud models keep their own temperature: some reject any other.
func TestPredictLeavesACloudModelsTemperature(t *testing.T) {
	_, model := predictWith(t, "openrouter",
		`{"merchantName":"IndiGo","suggestedTag":"Travel - LT","confidence":80}`)
	require.Zero(t, model.requests[0].Temperature)
}

func TestRetryReason(t *testing.T) {
	require.Equal(t, "You left suggestedTag empty.", retryReason(" "))
	require.Equal(t, `"Flights" is not a category name from the CATEGORIES list.`, retryReason("Flights"))
}

type pastChoices []sharedModel.MemoryPast

func (p pastChoices) Past(context.Context, uuid.UUID, ports.ExtractedEntities) ([]sharedModel.MemoryPast, error) {
	return p, nil
}

func TestPredictSeesWhereTheMerchantWentBefore(t *testing.T) {
	tel, err := otelSDK.NewTelemetry(context.Background(), otelSDK.Config{ServiceName: "cipher-test", OtelSdkDisabled: true})
	require.NoError(t, err)
	model := &scriptedLLM{replies: []string{`{"merchantName":"Amazon Pay","businessType":"shop","suggestedTag":"Meds","confidence":99}`}}
	a := NewLLMAdapter(Config{
		Client: llm.NewObservedLLM(model, tel, "test"), Provider: "ollama", Model: "m", Categories: categoryRepo{categories: budgetCategories}, CallTimeout: time.Minute,
		Merchants: pastChoices{
			{PayeeName: "Amazon", CategoryName: "✈️ Travel - LT", Date: time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC), Amount: -899, Applies: sharedModel.MemoryOnce},
			{PayeeName: "Amazon Pharmacy", CategoryName: "💊 Meds", Date: time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC), Amount: -300},
			{PayeeName: "Amazon", CategoryName: "Hidden", Date: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)},
		},
	})
	res, err := a.Predict(sharedUtils.WithBudgetID(context.Background(), uuid.New()), ports.Message{Body: "Rs.310 spent at AMAZON"}, ports.ExtractedEntities{Channel: "CARD", Merchant: "AMAZON", Amount: -310})
	require.NoError(t, err)
	require.Equal(t, "💊 Meds", res.CategoryName)
	require.Equal(t, "Amazon Pharmacy", res.PayeeName, "the payee that category had")
	require.Equal(t, historyMaxConfidence, res.Confidence, "a person still looks at it")
	sent := model.requests[0].Messages[1].Content[0].Text
	require.Contains(t, sent, ":\n1. 2 Nov 2026, amount 300.00: category \"Meds\"\nThey")
	require.NotContains(t, sent, "Hidden")
	require.NotContains(t, sent, "899", "an exception says nothing about this one")

	require.Empty(t, merchantChoices{{MemoryPast: sharedModel.MemoryPast{Applies: sharedModel.MemoryOnce}}}.prompt(), "only exceptions")
}
