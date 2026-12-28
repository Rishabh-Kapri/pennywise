package resolver

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/decisions"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/client"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/llmusage"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/privacy"

	"github.com/google/uuid"
)

// maskedDecisions sends a decision model only what its rules allow.
type maskedDecisions struct {
	inner decisions.Decisions
	model sharedModel.UserLLMModel
}

func (d maskedDecisions) Ask(
	ctx context.Context,
	req sharedModel.DecisionRequest,
) (*sharedModel.DecisionResponse, error) {
	session := privacy.ForModel(ctx, d.model, llmusage.PurposeFrom(ctx, sharedModel.LLMPurposeDecision))
	// Rebuilding the message does not independently validate answer choices.
	// Apply the same query and choice filtering at both provider boundaries.
	req, err := session.Decision(req)
	if err != nil {
		return nil, err
	}
	res, err := d.inner.Ask(session.WithFilter(ctx), req)
	return session.DecisionAnswer(res), err
}

// maskedEmbedder masks identifiers the same way every time, since stored
// vectors are compared with new ones.
type maskedEmbedder struct {
	inner client.Embedder
	owner uuid.UUID
	local bool
}

func (e maskedEmbedder) Embed(ctx context.Context, model string, text string) ([]float64, error) {
	// What is embedded is who was paid, which may be a person.
	if !e.local && llmusage.PurposeFrom(ctx, sharedModel.LLMPurposeOther) != sharedModel.LLMPurposeModelTest {
		return nil, privacy.ErrNotRebuilt
	}
	return e.inner.Embed(ctx, model, privacy.StableMask(e.owner[:], text))
}
