// Package factory picks and builds the adapter a budget runs for each step.
//
// Every pipeline factory works the same way: load its file from the catalog,
// check cipher can run every adapter in it, then per job pick the budget's
// attempts for a step and build an adapter (or a fallback chain) from them.
// Only the builder tables and the ports differ.
package factory

import (
	"context"
	"slices"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/pipeline"
)

type ownServerKey struct{}

// ownServerOnly leaves every cloud model out of the steps built under ctx,
// whatever the owner allows it: for what says where someone lives.
func ownServerOnly(ctx context.Context) context.Context {
	return context.WithValue(ctx, ownServerKey{}, true)
}

// stepSource picks what a budget runs for each step of one pipeline: the
// file's default, the budget's override, and the owner's usable models.
type stepSource struct {
	pipeline *pipeline.Pipeline
	deps     Deps
}

func (s stepSource) step(id pipeline.StepID) (pipeline.Step, error) {
	step, ok := s.pipeline.Step(id)
	if !ok {
		return step, errs.New(errs.CodePipelineInvalid, "%s pipeline has no %s step", s.pipeline.ID, id)
	}
	return step, nil
}

// override is what the budget changed about a step, nil for nothing.
func (s stepSource) override(
	ctx context.Context, budgetID uuid.UUID, id pipeline.StepID,
) (*sharedModel.PipelineStepOverride, error) {
	overrides, err := s.deps.PipelineSteps.ListByBudgetAndPipeline(ctx, budgetID, s.pipeline.ID)
	if err != nil {
		return nil, err
	}
	for i := range overrides {
		if overrides[i].Step == string(id) {
			return &overrides[i], nil
		}
	}
	return nil, nil
}

// Enabled reports whether the budget runs stepID: only an optional step can
// be turned off.
func (s stepSource) Enabled(ctx context.Context, budgetID uuid.UUID, stepID pipeline.StepID) (bool, error) {
	step, err := s.step(stepID)
	if err != nil || !step.Optional {
		return err == nil, err
	}
	override, err := s.override(ctx, budgetID, stepID)
	if err != nil {
		return false, err
	}
	return override == nil || pipeline.Enabled(step, override), nil
}

// Pick is one of the owner's models, and the adapter to use it with. A blank
// Adapter is the step's first that takes such a model.
type Pick struct {
	ModelID uuid.UUID `json:"model"`
	Adapter string    `json:"adapter,omitempty"`
	// ShowAll lets it see what a model on the owner's own server would. Only the
	// owner may say so, which the caller checks.
	ShowAll bool `json:"-"`
}

// shownAllKey carries the model that may see everything at one step.
type shownAllKey struct {
	pipeline string
	step     pipeline.StepID
}

// shownAll marks the model picked for stepID with ShowAll. Every other one, a
// fallback too, keeps its privacy settings.
func (s stepSource) shownAll(ctx context.Context, stepID pipeline.StepID, models []sharedModel.UserLLMModel) []sharedModel.UserLLMModel {
	id, ok := ctx.Value(shownAllKey{string(s.pipeline.ID), stepID}).(uuid.UUID)
	if !ok {
		return models
	}
	models = slices.Clone(models)
	for i := range models {
		models[i].ShownAll = models[i].ID == id && !models[i].Local()
	}
	return models
}

// WithModel makes the steps built under the returned ctx run stepID with one of
// the owner's models alone. The budget's settings stay as they are.
func (s stepSource) WithModel(
	ctx context.Context, budgetID uuid.UUID, stepID pipeline.StepID, pick Pick,
) (context.Context, error) {
	step, err := s.step(stepID)
	if err != nil {
		return nil, err
	}
	models, err := s.deps.LLMModels.ListUsableForBudget(ctx, budgetID)
	if err != nil {
		return nil, err
	}
	if pick.ShowAll {
		ctx = context.WithValue(ctx, shownAllKey{string(s.pipeline.ID), stepID}, pick.ModelID)
		models = s.shownAll(ctx, stepID, models)
	}
	choice, err := pipeline.ChoiceOf(step, pick.Adapter, pick.ModelID, models)
	if err != nil {
		return nil, err
	}
	return pipeline.WithChoice(ctx, choice), nil
}

func (s stepSource) attempts(
	ctx context.Context,
	budgetID uuid.UUID,
	stepID pipeline.StepID,
) ([]pipeline.Attempt, error) {
	log := logger.Logger(ctx).With("pipeline", s.pipeline.ID, "step", stepID, "budgetId", budgetID)

	step, err := s.step(stepID)
	if err != nil {
		log.Error("step missing from the pipeline file", "error", err)
		return nil, err
	}
	log.Debug("step config",
		"defaultAdapter", step.DefaultAdapter, "fallback", step.Fallback, "adapters", adapterIDs(step))

	override, err := s.override(ctx, budgetID, stepID)
	if err != nil {
		log.Error("loading the budget's overrides failed", "error", err)
		return nil, err
	}
	// A person's pick for this run, made when sending a message through again or
	// trying something out.
	if choice, ok := pipeline.ChoiceFor(ctx, stepID); ok {
		override = pipeline.ApplyChoice(override, s.pipeline.ID, choice)
		log.Info("using the step choice made for this run", "adapter", choice.Adapter, "modelId", choice.ModelID)
	}
	log.Debug("budget override", "override", describeOverride(override))

	models, err := s.deps.LLMModels.ListUsableForBudget(ctx, budgetID)
	if err != nil {
		log.Error("loading the owner's models failed", "error", err)
		return nil, err
	}
	models = s.shownAll(ctx, stepID, models)
	if only, _ := ctx.Value(ownServerKey{}).(bool); only {
		models = slices.DeleteFunc(slices.Clone(models), func(m sharedModel.UserLLMModel) bool { return !m.Local() })
	}
	log.Debug("usable models", "count", len(models), "models", describeModels(models))

	if pick, ok := pipeline.ReceiptModelFrom(ctx); ok && s.pipeline.ID == pipeline.ReceiptPipeline && stepID == pipeline.StepReceiptRead {
		m, err := pipeline.PickReceiptModel(models, pick)
		if err != nil {
			return nil, err
		}
		adapter, _ := step.Adapter(step.DefaultAdapter)
		log.Info("using the model picked for this receipt", "modelId", m.ID, "ignorePrivacy", pick.IgnorePrivacy)
		return []pipeline.Attempt{{Adapter: adapter.ID, Model: &m, MaxTokens: adapter.MaxTokens}}, nil
	}

	view := pipeline.Resolve(step, override, models)
	if view.Warning != "" {
		log.Warn("step can't use what was chosen for it", "warning", view.Warning)
	}

	attempts := pipeline.Attempts(step, override, models)
	if len(attempts) == 0 {
		err := errs.New(errs.CodeAIProviderNotConfigured, "%s needs a model; add one in Settings -> AI", step.Label)
		log.Error("step has nothing to run", "error", err)
		return nil, err
	}
	log.Debug("attempts", "fallback", view.Effective.Fallback, "attempts", describeAttempts(attempts))
	return attempts, nil
}
