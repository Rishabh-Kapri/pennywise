package resolver

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/agent/decisions"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/client"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/llmusage"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/privacy"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"

	"github.com/google/uuid"
)

// maskedDecisions sends a decision model only what its rules allow.
type maskedDecisions struct {
	inner decisions.Decisions
	rules sharedModel.LLMPrivacy
}

func (d maskedDecisions) Ask(
	ctx context.Context,
	req sharedModel.DecisionRequest,
) (*sharedModel.DecisionResponse, error) {
	session := privacy.NewSession(d.rules, llmusage.PurposeFrom(ctx, sharedModel.LLMPurposeDecision))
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
}

func (e maskedEmbedder) Embed(ctx context.Context, model string, text string) ([]float64, error) {
	return e.inner.Embed(ctx, model, privacy.StableMask(e.owner[:], text))
}
