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
	qwen := sharedModel.UserLLMModel{ID: uuid.New(), Kind: sharedModel.LLMModelChat, Slug: "qwen3.5:9b", IsDefault: true}
	haiku := sharedModel.UserLLMModel{ID: uuid.New(), Kind: sharedModel.LLMModelChat, Slug: "claude-haiku"}
	src, err := loadPipeline(pipeline.MessagePipeline, Deps{
		PipelineSteps: stepOverrides{rows: []sharedModel.PipelineStepOverride{
			{Pipeline: pipeline.MessagePipeline, Step: string(pipeline.StepPredict), Fallback: new(true)},
		}},
		LLMModels: usableModels{models: []sharedModel.UserLLMModel{qwen, haiku}},
	})
	if err != nil {
		t.Fatal(err)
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

// A model picked for a receipt reads it alone, and does nothing else.
func TestAttemptsUseTheReceiptsModel(t *testing.T) {
	local := sharedModel.UserLLMModel{ID: uuid.New(), Kind: sharedModel.LLMModelChat, Provider: sharedModel.LLMProviderOllama, Slug: "qwen", IsDefault: true}
	cloud := sharedModel.UserLLMModel{ID: uuid.New(), Kind: sharedModel.LLMModelChat, Provider: sharedModel.LLMProviderOpenRouter, Slug: "haiku"}
	src, err := loadPipeline(pipeline.ReceiptPipeline, Deps{
		PipelineSteps: stepOverrides{rows: []sharedModel.PipelineStepOverride{
			{Pipeline: pipeline.ReceiptPipeline, Step: string(pipeline.StepReceiptRead), Fallback: new(true)},
		}},
		LLMModels: usableModels{models: []sharedModel.UserLLMModel{local, cloud}},
	})
	if err != nil {
		t.Fatal(err)
	}
	with := func(pick sharedModel.ReceiptModel, step pipeline.StepID) ([]pipeline.Attempt, error) {
		return src.attempts(pipeline.WithReceiptModel(context.Background(), &pick), uuid.New(), step)
	}
	read, err := with(sharedModel.ReceiptModel{ID: cloud.ID, IgnorePrivacy: true}, pipeline.StepReceiptRead)
	if err != nil || len(read) != 1 || read[0].Model.ID != cloud.ID || read[0].MaxTokens == 0 {
		t.Fatalf("read: %+v, %v", read, err)
	}
	sort, err := with(sharedModel.ReceiptModel{ID: cloud.ID, IgnorePrivacy: true}, pipeline.StepReceiptCategorize)
	if err != nil || len(sort) != 1 || sort[0].Model.ID != local.ID {
		t.Fatalf("categories: %+v, %v", sort, err)
	}
	// Its settings may have changed since. Another model is never used instead.
	if got, err := with(sharedModel.ReceiptModel{ID: cloud.ID}, pipeline.StepReceiptRead); err == nil {
		t.Fatalf("used %+v", got)
	}
}

// Order emails say where someone lives, so no setting sends one to the cloud.
func TestEmailedReceiptsStayOnTheOwnServer(t *testing.T) {
	allowed := sharedModel.LLMPrivacy{sharedModel.LLMPrivacyReceipts: {Mode: sharedModel.LLMPrivacyExact}}
	cloud := sharedModel.UserLLMModel{ID: uuid.New(), Kind: sharedModel.LLMModelChat, Provider: sharedModel.LLMProviderOpenRouter, Slug: "haiku", IsDefault: true, Privacy: allowed}
	home := sharedModel.UserLLMModel{ID: uuid.New(), Kind: sharedModel.LLMModelChat, Provider: sharedModel.LLMProviderOllama, Slug: "qwen"}
	source := func(models ...sharedModel.UserLLMModel) stepSource {
		src, err := loadPipeline(pipeline.ReceiptPipeline, Deps{PipelineSteps: stepOverrides{rows: []sharedModel.PipelineStepOverride{
			{Pipeline: pipeline.ReceiptPipeline, Step: string(pipeline.StepReceiptRead), ModelID: &cloud.ID, Fallback: new(true)},
		}}, LLMModels: usableModels{models: models}})
		if err != nil {
			t.Fatal(err)
		}
		return src
	}
	got, err := source(cloud, home).attempts(ownServerOnly(context.Background()), uuid.New(), pipeline.StepReceiptRead)
	if err != nil || len(got) != 1 || got[0].Model.ID != home.ID {
		t.Fatalf("%+v, %v", got, err)
	}
	if got, err := source(cloud).attempts(ownServerOnly(context.Background()), uuid.New(), pipeline.StepReceiptRead); err == nil {
		t.Fatalf("read by %+v", got)
	}
}
