package pipeline

import (
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"

	"github.com/google/uuid"
)

// OverrideView is a stored override as the UI sees it.
type OverrideView struct {
	Adapter   *string    `json:"adapter"`
	ModelID   *uuid.UUID `json:"modelId"`
	Fallback  *bool      `json:"fallback"`
	Enabled   *bool      `json:"enabled"`
	UpdatedAt time.Time  `json:"updatedAt"`
}

// StepView is a pipeline step with a budget's override applied.
type StepView struct {
	Step
	Override  *OverrideView `json:"override"`
	Effective Choice        `json:"effective"`
	// Warning says why a stored override isn't being used, or that the step
	// needs a model the owner hasn't set up.
	Warning string `json:"warning,omitempty"`
}

// PipelineView is one pipeline with a budget's overrides applied.
type PipelineView struct {
	ID          string     `json:"id"`
	Label       string     `json:"label"`
	Description string     `json:"description"`
	Version     int        `json:"version"`
	Steps       []StepView `json:"steps"`
}

// CatalogView is every pipeline for one budget.
type CatalogView struct {
	// Defaults are the owner's default model of each kind they have set up,
	// shared by every pipeline.
	Defaults  map[model.LLMModelKind]*ModelRef `json:"defaults"`
	Pipelines []PipelineView                   `json:"pipelines"`
}

// BuildView resolves every step of p for a budget. overrides may include
// other pipelines' rows; they're ignored.
func BuildView(p *Pipeline, overrides []model.PipelineStepOverride, models []model.UserLLMModel) PipelineView {
	byStep := map[string]*model.PipelineStepOverride{}
	for i := range overrides {
		if overrides[i].Pipeline == p.ID {
			byStep[overrides[i].Step] = &overrides[i]
		}
	}
	view := PipelineView{
		ID:          p.ID,
		Label:       p.Label,
		Description: p.Description,
		Version:     p.Version,
		Steps:       make([]StepView, 0, len(p.Steps)),
	}
	for _, s := range p.Steps {
		view.Steps = append(view.Steps, Resolve(s, byStep[string(s.ID)], models))
	}
	return view
}

// BuildCatalogView resolves every pipeline for a budget.
func BuildCatalogView(c *Catalog, overrides []model.PipelineStepOverride, models []model.UserLLMModel) CatalogView {
	view := CatalogView{
		Defaults:  map[model.LLMModelKind]*ModelRef{},
		Pipelines: make([]PipelineView, 0, len(c.Pipelines)),
	}
	for _, kind := range []model.LLMModelKind{model.LLMModelChat, model.LLMModelDecision} {
		if m, ok := DefaultOf(models, kind); ok {
			view.Defaults[kind] = refOf(m)
		}
	}
	for _, p := range c.Pipelines {
		view.Pipelines = append(view.Pipelines, BuildView(p, overrides, models))
	}
	return view
}
