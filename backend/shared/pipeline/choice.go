package pipeline

import (
	"context"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"

	"github.com/google/uuid"
)

type choiceKey struct{}

// WithChoice carries a person's pick for one step of the message pipeline (a
// message's Choice) in ctx, for the step's adapter to be built from. A nil
// choice leaves ctx as it is.
func WithChoice(ctx context.Context, choice *model.MessageStepChoice) context.Context {
	if choice == nil || choice.Step == "" {
		return ctx
	}
	return context.WithValue(ctx, choiceKey{}, *choice)
}

// ChoiceFor returns the pick for step carried in ctx, if any.
func ChoiceFor(ctx context.Context, step StepID) (model.MessageStepChoice, bool) {
	choice, ok := ctx.Value(choiceKey{}).(model.MessageStepChoice)
	if !ok || choice.Step != string(step) {
		return model.MessageStepChoice{}, false
	}
	return choice, true
}

// ApplyChoice puts a person's pick over the budget's override for its step. A
// picked model runs alone: fallback is off for that run.
func ApplyChoice(
	override *model.PipelineStepOverride,
	pipelineID string,
	choice model.MessageStepChoice,
) *model.PipelineStepOverride {
	merged := model.PipelineStepOverride{Pipeline: pipelineID, Step: choice.Step}
	if override != nil {
		merged = *override
	}
	if choice.Adapter != "" {
		adapter := choice.Adapter
		merged.Adapter = &adapter
	}
	if choice.ModelID != nil {
		modelID, off := *choice.ModelID, false
		merged.ModelID, merged.Fallback = &modelID, &off
	}
	return &merged
}

// ChoiceOf runs step with one model. adapterID says which way to use it; blank
// is the first of the step's adapters that takes that kind of model. It fails
// when the step can't, instead of falling back to another.
func ChoiceOf(step Step, adapterID string, modelID uuid.UUID, models []model.UserLLMModel) (*model.MessageStepChoice, error) {
	m, ok := findModel(models, modelID)
	if !ok {
		return nil, errs.New(errs.CodeInvalidArgument, "that model isn't set up in Settings → AI")
	}
	if _, ok := findModel(allowed(step, models), modelID); !ok {
		return nil, errs.New(errs.CodeInvalidArgument, "%s's privacy settings don't allow this step: %s", m.Slug, step.Label)
	}
	for _, a := range step.Adapters {
		if a.UsesModel && a.ModelKind == m.Kind && !a.Unavailable && (adapterID == "" || a.ID == adapterID) {
			return &model.MessageStepChoice{Step: string(step.ID), Adapter: a.ID, ModelID: &modelID}, nil
		}
	}
	return nil, errs.New(errs.CodeInvalidArgument, "%s can't run with %s, a %s model", step.Label, m.Slug, m.Kind)
}
