package factory

import (
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/adapters/cloud"
	decisionsAdapter "github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/adapters/decisions"
	llmAdapter "github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/adapters/llm"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/adapters/localocr"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/memory"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/resolver"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/pipeline"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

// Deps is what the pipelines' adapters run with. Categories, Aliases, Merchants and
// Sources are the message pipeline's only.
type Deps struct {
	PipelineSteps repository.PipelineStepRepository
	LLMModels     repository.UserLLMModelRepository
	Categories    repository.CategoryRepository
	Aliases       repository.CounterpartyAliasRepository
	Merchants     memory.Merchants
	// Sources has the past payments predict compares with. May be nil.
	Sources repository.TransactionSourceRepository
	Clients resolver.Resolver
	// LLMCallTimeout bounds each chat model call (CIPHER_LLM_CALL_TIMEOUT).
	LLMCallTimeout time.Duration
}

// llm answers a step with the owner's chat model.
func (d Deps) llm(attempt pipeline.Attempt) (llmAdapter.LLM, error) {
	client, err := d.Clients.ResolveLLM(*attempt.Model)
	if err != nil {
		return nil, err
	}
	cfg := llmAdapter.Config{
		Client:      client,
		Provider:    string(attempt.Model.Provider),
		Model:       attempt.Model.Slug,
		MaxTokens:   attempt.MaxTokens,
		Categories:  d.Categories,
		Merchants:   d.Merchants,
		History:     d.Sources,
		CallTimeout: d.LLMCallTimeout,
	}
	if attempt.Model.Redacts(sharedModel.LLMPrivacyCategories) {
		// Past payments name the people they went to.
		cfg.Categories, cfg.History, cfg.Merchants = cloud.Categories{CategoryRepository: d.Categories}, nil, nil
	}
	return llmAdapter.NewLLMAdapter(cfg), nil
}

func (d Deps) decisions(attempt pipeline.Attempt) (decisionsAdapter.DecisionAdapter, error) {
	client, err := d.Clients.ResolveDecisions(*attempt.Model)
	if err != nil {
		return nil, err
	}
	return decisionsAdapter.NewDecisionsAdapter(client, attempt.Model.Slug), nil
}

// localOCR reads pages with a vision model on the owner's local provider
// (glm-ocr on Ollama). localocr refuses a cloud client, so the chain skips one,
// unless the owner lets it see this.
func (d Deps) localOCR(attempt pipeline.Attempt) (ports.StatementImport, error) {
	client, err := d.Clients.ResolveLLM(*attempt.Model)
	if err != nil {
		return nil, err
	}
	return localocr.NewOCRAdapter(client, localocr.OCRConfig{
		Provider:  string(attempt.Model.Provider),
		Model:     attempt.Model.Slug,
		MaxTokens: attempt.MaxTokens,
		Cloud:     attempt.Model.ShownAll,
	})
}
