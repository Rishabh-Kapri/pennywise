package factory

import (
	"context"
	"testing"

	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/pipeline"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
)

func TestCipherRunsEveryAdapterInItsPipelines(t *testing.T) {
	catalog, err := pipeline.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{pipeline.MessagePipeline, pipeline.StatementPipeline} {
		p, ok := catalog.Pipeline(id)
		if !ok {
			t.Fatalf("no %s pipeline", id)
		}
		if err := checkKnown(p); err != nil {
			t.Errorf("%s: %v", id, err)
		}
	}
}

func TestAnAdapterCipherLacksFailsTheCheck(t *testing.T) {
	p := &pipeline.Pipeline{ID: "message", Steps: []pipeline.Step{
		{ID: pipeline.StepCheck, Adapters: []pipeline.Adapter{{ID: "regex"}, {ID: "crystal-ball"}}},
	}}
	if err := checkKnown(p); err == nil {
		t.Fatal("want an error for an unknown adapter")
	}

	p = &pipeline.Pipeline{ID: "message", Steps: []pipeline.Step{{ID: "categorise"}}}
	if err := checkKnown(p); err == nil {
		t.Fatal("want an error for an unknown step")
	}
}

type stepOverrides struct {
	repository.PipelineStepRepository
	rows []sharedModel.PipelineStepOverride
}

func (s stepOverrides) ListByBudgetAndPipeline(context.Context, uuid.UUID, string) ([]sharedModel.PipelineStepOverride, error) {
	return s.rows, nil
}

type usableModels struct {
	repository.UserLLMModelRepository
	models []sharedModel.UserLLMModel
}

func (u usableModels) ListUsableForBudget(
	context.Context, uuid.UUID, ...sharedModel.LLMModelKind,
) ([]sharedModel.UserLLMModel, error) {
	return u.models, nil
}

// A model picked for a rerun runs alone for its step, even where the budget
// has fallback on; other steps and runs keep the budget's settings.
func TestAttemptsUseTheRunsChoice(t *testing.T) {
	p, err := loadPipeline(pipeline.MessagePipeline)
	if err != nil {
		t.Fatal(err)
	}
	qwen := sharedModel.UserLLMModel{ID: uuid.New(), Kind: sharedModel.LLMModelChat, Slug: "qwen3.5:9b", IsDefault: true}
	haiku := sharedModel.UserLLMModel{ID: uuid.New(), Kind: sharedModel.LLMModelChat, Slug: "claude-haiku"}
	on := true
	src := stepSource{
		pipeline: p,
		pipelineSteps: stepOverrides{rows: []sharedModel.PipelineStepOverride{
			{Pipeline: pipeline.MessagePipeline, Step: string(pipeline.StepPredict), Fallback: &on},
		}},
		llmModels: usableModels{models: []sharedModel.UserLLMModel{qwen, haiku}},
	}
	budget := uuid.New()

	plain, err := src.attempts(context.Background(), budget, pipeline.StepPredict)
	if err != nil || len(plain) != 2 || plain[0].Model.ID != qwen.ID {
		t.Fatalf("without a choice: %+v, %v", plain, err)
	}

	ctx := pipeline.WithChoice(context.Background(), &sharedModel.MessageStepChoice{
		Step: string(pipeline.StepPredict), ModelID: &haiku.ID,
	})
	picked, err := src.attempts(ctx, budget, pipeline.StepPredict)
	if err != nil || len(picked) != 1 || picked[0].Model.ID != haiku.ID {
		t.Fatalf("with a choice: %+v, %v", picked, err)
	}

	other, err := src.attempts(ctx, budget, pipeline.StepExtract)
	if err != nil || len(other) != 1 || other[0].Model.ID != qwen.ID {
		t.Fatalf("another step: %+v, %v", other, err)
	}
}
