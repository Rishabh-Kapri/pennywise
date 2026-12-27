package pipeline

import (
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

// ValidateOverride checks a budget's requested change to step before it's
// stored. Unlike Resolve, it rejects instead of falling back: the user is
// there to fix it. Every rejection has code errs.CodePipelineInvalidOverride
// and a Message written for the user.
func ValidateOverride(step Step, o model.PipelineStepOverride, models []model.UserLLMModel) error {
	invalid := func(format string, args ...any) error {
		return errs.New(errs.CodePipelineInvalidOverride, format, args...)
	}
	if !step.Editable() {
		return invalid("%s has nothing to change", step.Label)
	}

	adapterID := step.DefaultAdapter
	if o.Adapter != nil {
		a, ok := step.Adapter(*o.Adapter)
		if !ok {
			return invalid("%s can't run with %q", step.Label, *o.Adapter)
		}
		if a.Unavailable {
			return invalid("%s isn't available yet", a.Label)
		}
		adapterID = a.ID
	}
	adapter, _ := step.Adapter(adapterID)

	if o.Enabled != nil && !*o.Enabled && !step.Optional {
		return invalid("%s can't be turned off", step.Label)
	}

	if o.Fallback != nil && !adapter.UsesModel {
		return invalid("%s doesn't use a model, so it has nothing to fall back to", adapter.Label)
	}

	if o.ModelID != nil {
		if !adapter.UsesModel {
			return invalid("%s doesn't use a model", adapter.Label)
		}
		m, ok := findModel(models, *o.ModelID)
		if !ok {
			return invalid("that model isn't set up in Settings → AI")
		}
		if m.Kind != adapter.ModelKind {
			return invalid(
				"%s needs a %s model, and %s is a %s model",
				adapter.Label,
				adapter.ModelKind,
				m.Slug,
				m.Kind,
			)
		}
		if m.PrivacyRule(step.Task()).Mode == model.LLMPrivacyOff {
			return invalid("%s's privacy settings don't allow this step", m.Slug)
		}
	}
	return nil
}

// ValidateRerun rejects an override that would leave a step and the step it
// reruns (RerunOf) with the same adapter and model: the rerun would read the
// same way again. o is the change being made to stepID; overrides are the
// budget's stored ones for p, whose row for stepID o replaces.
func ValidateRerun(
	p *Pipeline,
	stepID StepID,
	o *model.PipelineStepOverride,
	overrides []model.PipelineStepOverride,
	models []model.UserLLMModel,
) error {
	choice := func(id StepID) (Step, Choice, bool) {
		step, ok := p.Step(id)
		if !ok {
			return Step{}, Choice{}, false
		}
		if id == stepID {
			return step, Resolve(step, o, models).Effective, true
		}
		for i := range overrides {
			if overrides[i].Pipeline == p.ID && overrides[i].Step == string(id) {
				return step, Resolve(step, &overrides[i], models).Effective, true
			}
		}
		return step, Resolve(step, nil, models).Effective, true
	}

	for _, s := range p.Steps {
		if s.RerunOf == "" || (s.ID != stepID && s.RerunOf != stepID) {
			continue
		}
		rerun, a, okA := choice(s.ID)
		first, b, okB := choice(s.RerunOf)
		// A rerun that's off never runs, so it can't read the same way again.
		if !okA || !okB || !a.Enabled || !sameChoice(a, b) {
			continue
		}
		with := a.Adapter
		if a.Model != nil {
			with += " with " + a.Model.Slug
		}
		return errs.New(
			errs.CodePipelineInvalidOverride,
			"%s runs %s again another way, so the two can't both use %s. Pick a different way or model for one of them.",
			rerun.Label, first.Label, with,
		)
	}
	return nil
}

func sameChoice(a, b Choice) bool {
	if a.Adapter != b.Adapter {
		return false
	}
	if a.Model == nil || b.Model == nil {
		return a.Model == nil && b.Model == nil
	}
	return a.Model.ID == b.Model.ID
}
