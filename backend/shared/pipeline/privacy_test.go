package pipeline

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
)

func TestModelKeptOffATask(t *testing.T) {
	c, err := Load()
	require.NoError(t, err)
	off := func(task model.LLMPrivacyTask) model.LLMPrivacy {
		return model.LLMPrivacy{task: {Mode: model.LLMPrivacyOff}}
	}
	first := model.UserLLMModel{ID: uuid.New(), Kind: model.LLMModelChat, Provider: model.LLMProviderOllama, Slug: "first", IsDefault: true, Privacy: off(model.LLMPrivacyCategories)}
	second := model.UserLLMModel{ID: uuid.New(), Kind: model.LLMModelChat, Slug: "second", Privacy: off(model.LLMPrivacyStatements)}
	models := []model.UserLLMModel{first, second}
	slugs := func(pipeline string, step StepID, override *model.PipelineStepOverride) (out []string) {
		p, _ := c.Pipeline(pipeline)
		s, _ := p.Step(step)
		for _, attempt := range Attempts(s, override, models) {
			out = append(out, attempt.Model.Slug)
		}
		return out
	}
	yes, llm := true, "llm"
	all := &model.PipelineStepOverride{Adapter: &llm, Fallback: &yes}
	for _, test := range []struct {
		pipeline string
		step     StepID
		want     []string
	}{
		{MessagePipeline, StepExtract, []string{"first", "second"}},
		{MessagePipeline, StepPredict, []string{"second"}},
		{StatementPipeline, StepStatementExtract, []string{"first"}},
	} {
		got := slugs(test.pipeline, test.step, all)
		if len(got) != len(test.want) || got[0] != test.want[0] {
			t.Errorf("%s %s = %v, want %v", test.pipeline, test.step, got, test.want)
		}
	}

	// Receipts stay on the owner's server unless they allow another model.
	cloud := model.UserLLMModel{ID: uuid.New(), Kind: model.LLMModelChat, Provider: model.LLMProviderOpenAI, Slug: "cloud", IsDefault: true}
	proxied := model.UserLLMModel{ID: uuid.New(), Kind: model.LLMModelChat, Provider: model.LLMProviderOllama, Slug: "big:120b-cloud"}
	home := model.UserLLMModel{ID: uuid.New(), Kind: model.LLMModelChat, Provider: model.LLMProviderOllama, Slug: "home"}
	receipts, _ := c.Pipeline(ReceiptPipeline)
	for _, step := range receipts.Steps {
		if got := Attempts(step, nil, []model.UserLLMModel{cloud, proxied, home}); len(got) != 1 || got[0].Model.Slug != "home" {
			t.Errorf("receipt %s = %+v, want home", step.ID, got)
		}
		if got := Attempts(step, nil, []model.UserLLMModel{cloud, proxied}); got != nil {
			t.Errorf("receipt %s ran on %s without being allowed", step.ID, got[0].Model.Slug)
		}
		allowed := cloud
		allowed.Privacy = model.LLMPrivacy{model.LLMPrivacyReceipts: {Mode: model.LLMPrivacyExact}}
		if got := Attempts(step, nil, []model.UserLLMModel{allowed}); len(got) != 1 {
			t.Errorf("receipt %s = %+v, want the allowed model", step.ID, got)
		}
	}

	// Statements never leave it, whatever the owner chose.
	opted := cloud
	opted.Privacy = model.LLMPrivacy{model.LLMPrivacyStatements: {Mode: model.LLMPrivacyExact}}
	statements, _ := c.Pipeline(StatementPipeline)
	read, _ := statements.Step(StepStatementExtract)
	if got := Attempts(read, all, []model.UserLLMModel{opted, proxied}); got != nil {
		t.Errorf("a statement went to %s", got[0].Model.Slug)
	}
	if got := Attempts(read, all, []model.UserLLMModel{opted, home}); len(got) != 1 || got[0].Model.Slug != "home" {
		t.Errorf("statement = %+v, want home", got)
	}

	p, _ := c.Pipeline(MessagePipeline)
	predict, _ := p.Step(StepPredict)
	chosen := model.PipelineStepOverride{Adapter: &llm, ModelID: &first.ID}
	if view := Resolve(predict, &chosen, models); view.Warning != warnModelBlocked || view.Effective.Model.Slug != "second" {
		t.Errorf("chosen but blocked: %+v %q", view.Effective.Model, view.Warning)
	}
	assert.Error(t, ValidateOverride(predict, chosen, models), "a blocked model can be chosen")
}
