package privacy

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/pipeline"
)

// Overriding the privacy settings for one receipt opens receipts only, and
// leaves the saved model as it was.
func TestPickedReceiptModel(t *testing.T) {
	cloud := model.UserLLMModel{
		ID: uuid.New(), Kind: model.LLMModelChat, Provider: model.LLMProviderOpenRouter, Slug: "haiku",
		Privacy: model.LLMPrivacy{model.LLMPrivacyReceipts: {Mode: model.LLMPrivacyOff}},
	}
	unset := model.UserLLMModel{ID: uuid.New(), Kind: model.LLMModelChat, Provider: model.LLMProviderOpenAI, Slug: "gpt"}
	decision := model.UserLLMModel{ID: uuid.New(), Kind: model.LLMModelDecision, Slug: "jev"}
	models := []model.UserLLMModel{cloud, unset, decision}
	allowed := func(m model.UserLLMModel, purpose model.LLMUsagePurpose) error {
		return ForModel(context.Background(), m, purpose).Allowed()
	}

	for _, m := range []model.UserLLMModel{cloud, unset} {
		_, err := pipeline.PickReceiptModel(models, model.ReceiptModel{ID: m.ID})
		require.ErrorContains(t, err, "privacy settings keep receipts from "+m.Slug)

		picked, err := pipeline.PickReceiptModel(models, model.ReceiptModel{ID: m.ID, IgnorePrivacy: true})
		require.NoError(t, err)
		require.NoError(t, allowed(picked, model.LLMPurposeReceiptRead))
		require.Error(t, allowed(picked, model.LLMPurposePipelineExtract), "bank messages stay protected")
		require.Error(t, allowed(picked, "statement_extract"), "statements never go to the cloud")
		require.Error(t, allowed(m, model.LLMPurposeReceiptRead), "the saved model changed")
	}
	for _, id := range []uuid.UUID{decision.ID, uuid.New()} {
		_, err := pipeline.PickReceiptModel(models, model.ReceiptModel{ID: id, IgnorePrivacy: true})
		require.ErrorContains(t, err, "turned off or removed")
	}
}
