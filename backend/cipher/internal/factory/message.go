package factory

import (
	"context"

	"github.com/google/uuid"

	aliasAdapter "github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/adapters/alias"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/adapters/cloud"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/adapters/regex"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/pipeline"
)

// MessagePipeline returns the adapter each message step runs for a budget.
type MessagePipeline interface {
	Check(ctx context.Context, budgetID uuid.UUID) (ports.CheckTransaction, error)
	Extract(ctx context.Context, budgetID uuid.UUID) (ports.ExtractTxn, error)
	Verify(ctx context.Context, budgetID uuid.UUID) (ports.Verifier, error)
	Lookup(ctx context.Context, budgetID uuid.UUID) (ports.MemoryLookup, error)
	Predict(ctx context.Context, budgetID uuid.UUID) (ports.PredictTxn, error)
	// Decide is no step of the pipeline file yet: only trying something out uses
	// it. It runs predict's model unless one was picked for predict.
	Decide(ctx context.Context, budgetID uuid.UUID) (ports.Decider, error)
	// Enabled reports whether the budget runs stepID; only optional steps
	// (verify, lookup, predict) can be off.
	Enabled(ctx context.Context, budgetID uuid.UUID, stepID pipeline.StepID) (bool, error)
	// WithModel picks the model of one step, for what is built under its ctx.
	WithModel(ctx context.Context, budgetID uuid.UUID, stepID pipeline.StepID, pick Pick) (context.Context, error)
}

type messagePipeline struct{ stepSource }

var (
	checkAdapters = builders[ports.CheckTransaction]{
		"regex": func(Deps, pipeline.Attempt) (ports.CheckTransaction, error) {
			return regex.NewCheckTransaction(), nil
		},
		"decisions": func(p Deps, a pipeline.Attempt) (ports.CheckTransaction, error) {
			next, err := p.decisions(a)
			return guard[ports.CheckTransaction](a, sharedModel.LLMPrivacyMessages, err, next, cloud.Checker{Next: next})
		},
		"llm": func(p Deps, a pipeline.Attempt) (ports.CheckTransaction, error) {
			next, err := p.llm(a)
			return guard[ports.CheckTransaction](a, sharedModel.LLMPrivacyMessages, err, next, cloud.Checker{Next: next})
		},
	}
	extractAdapters = builders[ports.ExtractTxn]{
		"llm": func(p Deps, a pipeline.Attempt) (ports.ExtractTxn, error) {
			next, err := p.llm(a)
			return guard[ports.ExtractTxn](a, sharedModel.LLMPrivacyMessages, err, next, cloud.Extractor{Next: next})
		},
	}
	verifyAdapters = builders[ports.Verifier]{
		"decisions": func(p Deps, a pipeline.Attempt) (ports.Verifier, error) {
			next, err := p.decisions(a)
			return guard[ports.Verifier](a, sharedModel.LLMPrivacyMessages, err, next, cloud.Verifier{Next: next})
		},
	}
	lookupAdapters = builders[ports.MemoryLookup]{
		"aliases": func(p Deps, _ pipeline.Attempt) (ports.MemoryLookup, error) {
			return aliasAdapter.NewLookup(p.Merchants, p.Aliases), nil
		},
	}
	predictAdapters = builders[ports.PredictTxn]{
		"llm": func(p Deps, a pipeline.Attempt) (ports.PredictTxn, error) {
			next, err := p.llm(a)
			return guard[ports.PredictTxn](a, sharedModel.LLMPrivacyCategories, err, next, cloud.Predictor{Next: next, Categories: p.Categories})
		},
	}
)

var deciders = builders[ports.Decider]{
	"llm": func(p Deps, a pipeline.Attempt) (ports.Decider, error) {
		next, err := p.llm(a)
		return guard[ports.Decider](a, sharedModel.LLMPrivacyMessages, err, next, cloud.Decider{Next: next})
	},
}

func (p messagePipeline) Decide(ctx context.Context, budgetID uuid.UUID) (ports.Decider, error) {
	return buildStep(ctx, p.stepSource, budgetID, pipeline.StepPredict, deciders,
		func(links []chainLink[ports.Decider]) ports.Decider { return links[0].port })
}

// guard returns the adapter a step runs with attempt's model: next as it is, or
// rebuilt, which sends only what the allow list lets through, when the model's
// privacy settings redact the task. The client refuses a call that skips this.
func guard[P any](attempt pipeline.Attempt, task sharedModel.LLMPrivacyTask, err error, next, rebuilt P) (P, error) {
	if err != nil {
		var zero P
		return zero, err
	}
	if attempt.Model.Redacts(task) {
		return rebuilt, nil
	}
	return next, nil
}

func NewMessagePipeline(deps Deps) (MessagePipeline, error) {
	steps, err := loadPipeline(pipeline.MessagePipeline, deps)
	if err != nil {
		return nil, err
	}
	return messagePipeline{steps}, nil
}

func (p messagePipeline) Check(ctx context.Context, budgetID uuid.UUID) (ports.CheckTransaction, error) {
	return buildStep(ctx, p.stepSource, budgetID, pipeline.StepCheck, checkAdapters,
		func(links []chainLink[ports.CheckTransaction]) ports.CheckTransaction { return checkChain{links} })
}

func (p messagePipeline) Extract(ctx context.Context, budgetID uuid.UUID) (ports.ExtractTxn, error) {
	return buildStep(ctx, p.stepSource, budgetID, pipeline.StepExtract, extractAdapters,
		func(links []chainLink[ports.ExtractTxn]) ports.ExtractTxn { return extractChain{links} })
}

func (p messagePipeline) Verify(ctx context.Context, budgetID uuid.UUID) (ports.Verifier, error) {
	return buildStep(ctx, p.stepSource, budgetID, pipeline.StepVerify, verifyAdapters,
		func(links []chainLink[ports.Verifier]) ports.Verifier { return verifyChain{links} })
}

// Lookup's adapters use no model, so there is one attempt and never a chain.
func (p messagePipeline) Lookup(ctx context.Context, budgetID uuid.UUID) (ports.MemoryLookup, error) {
	return buildStep(ctx, p.stepSource, budgetID, pipeline.StepLookup, lookupAdapters,
		func(links []chainLink[ports.MemoryLookup]) ports.MemoryLookup { return links[0].port })
}

func (p messagePipeline) Predict(ctx context.Context, budgetID uuid.UUID) (ports.PredictTxn, error) {
	return buildStep(ctx, p.stepSource, budgetID, pipeline.StepPredict, predictAdapters,
		func(links []chainLink[ports.PredictTxn]) ports.PredictTxn { return predictChain{links} })
}
