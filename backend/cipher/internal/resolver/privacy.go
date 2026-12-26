package resolver

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/agent/decisions"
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
	if err := session.Allowed(); err != nil {
		return nil, err
	}
	if privacy.Rebuilt(ctx) {
		// Nothing is left to mask, and an alias in the message wouldn't
		// match the same digits beside it.
		return d.inner.Ask(ctx, req)
	}
	req, err := session.Decision(req)
	if err != nil {
		return nil, err
	}
	res, err := d.inner.Ask(ctx, req)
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
