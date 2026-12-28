package postgres

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

func TestModelLimitsAndKeyPrivacy(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	keys, models := NewUserLLMProviderRepository(pool), NewUserLLMModelRepository(pool)
	userID, budgetID := newOwnedBudget(t, pool)
	const provider = model.LLMProviderOpenRouter
	_, err := keys.SetPrivacy(ctx, userID, provider, model.LLMPrivacy{})
	require.ErrorIs(t, err, repository.ErrLLMProviderNotFound)
	_, err = keys.Upsert(ctx, userID, repository.UserLLMProviderUpsert{Provider: provider, APIKeyEncrypted: []byte("sealed"), Enabled: true})
	require.NoError(t, err)

	price := model.LLMModelPricing{PriceInputPerMTokMicros: new(int64(150_000))}
	m, err := models.Create(ctx, userID, repository.UserLLMModelCreate{Provider: provider, Kind: model.LLMModelChat, Slug: "a", Pricing: price})
	require.NoError(t, err)
	require.Equal(t, price, m.LLMModelPricing)
	require.Nil(t, m.LastVerifiedAt)
	require.Equal(t, model.LLMModelLimits{}, m.LLMModelLimits, "no limits unless they are set")
	require.Empty(t, m.Privacy)

	limits := model.LLMModelLimits{MaxOutputTokens: new(900), ContextWindow: new(32768)}
	m, err = models.SetLimits(ctx, userID, m.ID, limits)
	require.NoError(t, err)
	require.Equal(t, limits, m.LLMModelLimits)

	totals, exact, off := model.LLMPrivacyRule{Mode: model.LLMPrivacyAggregates}, model.LLMPrivacyRule{Mode: model.LLMPrivacyExact}, model.LLMPrivacyRule{Mode: model.LLMPrivacyOff}
	setKey := func(rules model.LLMPrivacy) {
		key, err := keys.SetPrivacy(ctx, userID, provider, rules)
		require.NoError(t, err)
		require.Equal(t, rules, key.Privacy)
		require.Empty(t, key.APIKeyEncrypted)
	}
	usable := func() model.UserLLMModel {
		list, err := models.ListUsableForBudget(ctx, budgetID)
		require.NoError(t, err)
		require.Len(t, list, 1)
		return list[0]
	}
	setKey(model.LLMPrivacy{model.LLMPrivacyAssistant: totals})
	before := usable()
	require.Equal(t, model.LLMPrivacy{model.LLMPrivacyAssistant: totals}, before.Privacy, "a model follows its key")

	// Only what differs from the key stays with the model.
	m, err = models.SetPrivacy(ctx, userID, m.ID, model.LLMPrivacy{model.LLMPrivacyAssistant: totals, model.LLMPrivacyMessages: off})
	require.NoError(t, err)
	require.Equal(t, model.LLMPrivacy{model.LLMPrivacyAssistant: totals, model.LLMPrivacyMessages: off}, m.Privacy)
	setKey(model.LLMPrivacy{model.LLMPrivacyAssistant: off, model.LLMPrivacyMessages: exact})
	after := usable()
	require.Equal(t, model.LLMPrivacy{model.LLMPrivacyAssistant: off, model.LLMPrivacyMessages: off}, after.Privacy)
	require.True(t, after.KeyUpdatedAt.After(before.KeyUpdatedAt), "cipher rebuilds its clients")

	// A new key value keeps the rules.
	key, err := keys.Upsert(ctx, userID, repository.UserLLMProviderUpsert{Provider: provider, APIKeyEncrypted: []byte("other"), Enabled: true})
	require.NoError(t, err)
	require.Len(t, key.Privacy, 2)
}
