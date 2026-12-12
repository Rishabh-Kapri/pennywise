package postgres

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
)

// A model's price fills in the cost of calls whose provider reported none,
// both when they're recorded and, for earlier calls, when the price changes.
// A cost the provider reported is never touched.
func TestLLMModelPricing(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	keys := NewUserLLMProviderRepository(pool)
	models := NewUserLLMModelRepository(pool)
	usage := NewLLMUsageRepository(pool)

	userID, budgetID := uuid.New(), uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO auth_users (id) VALUES ($1)`, userID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO budgets (id, user_id, name) VALUES ($1, $2, 'B')`, budgetID, userID); err != nil {
		t.Fatal(err)
	}
	if _, err := keys.Upsert(ctx, userID, repository.UserLLMProviderUpsert{
		Provider: model.LLMProviderTypeSafe, APIKeyEncrypted: []byte("sealed"), Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	jev, err := models.Create(ctx, userID, repository.UserLLMModelCreate{
		Provider: model.LLMProviderTypeSafe, Kind: model.LLMModelDecision, Slug: "jev-latest",
		Endpoint: "https://api.typesafe.ai/v1/systemone", VerifiedAt: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	i64 := func(v int64) *int64 { return &v }
	i := func(v int) *int { return &v }
	record := func(status model.LLMUsageStatus, in, out *int, cost *int64) {
		t.Helper()
		if err := usage.Record(ctx, model.LLMUsage{
			BudgetID: &budgetID, UserID: &userID, ModelID: &jev.ID, Purpose: model.LLMPurposeDecision,
			Provider: "typesafe", Model: "typesafe/jev-1.13", InputTokens: in, OutputTokens: out,
			CostMicros: cost, Status: status,
		}); err != nil {
			t.Fatal(err)
		}
	}
	totals := func() model.LLMUsageTotals {
		t.Helper()
		var tt model.LLMUsageTotals
		if err := pool.QueryRow(ctx, `SELECT `+usageTotalsSQL+` FROM llm_usage WHERE model_id = $1`, jev.ID).
			Scan(usageTotalsDest(&tt)...); err != nil {
			t.Fatal(err)
		}
		return tt
	}

	// Before any price: unpriced, except the one the provider priced.
	record(model.LLMUsageStatusOK, nil, nil, nil)
	record(model.LLMUsageStatusOK, i(2000), i(500), nil)
	record(model.LLMUsageStatusError, nil, nil, nil)
	record(model.LLMUsageStatusOK, nil, nil, i64(42))
	if got := totals(); got.UnpricedCalls != 3 || got.CostMicros != 42 || got.EstimatedCalls != 0 {
		t.Fatalf("before pricing: %+v", got)
	}

	// $0.001 a call, $1 per million input tokens: the earlier calls are
	// repriced (a failed call pays no per-call price), the reported one kept.
	saved, err := models.SetPricing(ctx, userID, jev.ID, model.LLMModelPricing{
		PricePerCallMicros: i64(1000), PriceInputPerMTokMicros: i64(1_000_000),
	})
	if err != nil {
		t.Fatal(err)
	}
	if saved.PricePerCallMicros == nil || *saved.PricePerCallMicros != 1000 || saved.PriceOutputPerMTokMicros != nil {
		t.Fatalf("saved = %+v", saved.LLMModelPricing)
	}
	// 1000 + (1000 + 2000 tokens at $1/M = 2000) + 0 + 42
	if got := totals(); got.UnpricedCalls != 0 || got.EstimatedCalls != 3 || got.CostMicros != 1000+3000+0+42 {
		t.Fatalf("after pricing: %+v", got)
	}

	// A new call takes the price as it's recorded.
	record(model.LLMUsageStatusOK, nil, nil, nil)
	if got := totals(); got.EstimatedCalls != 4 || got.CostMicros != 4042+1000 {
		t.Fatalf("recorded with a price: %+v", got)
	}

	// Clearing the price takes its costs away again; the provider's stays.
	if _, err := models.SetPricing(ctx, userID, jev.ID, model.LLMModelPricing{}); err != nil {
		t.Fatal(err)
	}
	if got := totals(); got.UnpricedCalls != 4 || got.EstimatedCalls != 0 || got.CostMicros != 42 {
		t.Fatalf("after clearing: %+v", got)
	}

	// Someone else's model isn't found.
	if _, err := models.SetPricing(ctx, uuid.New(), jev.ID, model.LLMModelPricing{}); err == nil {
		t.Fatal("priced another user's model")
	}
}
