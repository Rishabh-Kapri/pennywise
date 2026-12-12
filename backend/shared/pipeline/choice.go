package pipeline

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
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
