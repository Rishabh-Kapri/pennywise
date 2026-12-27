package factory

import (
	"context"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/pipeline"
)

// loadPipeline reads one pipeline from the embedded catalog and checks cipher
// can run it.
func loadPipeline(id string, deps Deps) (stepSource, error) {
	catalog, err := pipeline.Load()
	if err != nil {
		return stepSource{}, err
	}
	p, ok := catalog.Pipeline(id)
	if !ok {
		return stepSource{}, errs.New(errs.CodePipelineInvalid, "no %s pipeline", id)
	}
	if err := checkKnown(p); err != nil {
		return stepSource{}, err
	}
	logger.Logger(context.Background()).Info(
		"pipeline loaded", "pipeline", p.ID, "version", p.Version, "steps", len(p.Steps))
	return stepSource{pipeline: p, deps: deps}, nil
}

// checkKnown fails when the pipeline file has a step or adapter cipher can't
// run, so a new one in the file fails at startup instead of on a job.
// Unavailable adapters can't be picked, so they needn't exist yet.
func checkKnown(p *pipeline.Pipeline) error {
	known, ok := knownAdapters()[p.ID]
	if !ok {
		return errs.New(errs.CodePipelineInvalid, "cipher can't run the %s pipeline", p.ID)
	}
	for _, step := range p.Steps {
		if notCipherSteps[p.ID][step.ID] {
			continue
		}
		adapters, ok := known[step.ID]
		if !ok {
			return errs.New(errs.CodePipelineInvalid, "cipher can't run %s step %q", p.ID, step.ID)
		}
		for _, adapter := range step.Adapters {
			if adapter.Unavailable || adapters[adapter.ID] {
				continue
			}
			return errs.New(errs.CodePipelineInvalid, "cipher has no %q adapter for %s step %q",
				adapter.ID, p.ID, step.ID)
		}
	}
	return nil
}

// knownAdapters is every adapter ID cipher runs, by pipeline and step. Two
// pipelines can share a step ID (both have "extract"), so it's keyed by
// pipeline first.
func knownAdapters() map[string]map[pipeline.StepID]map[string]bool {
	return map[string]map[pipeline.StepID]map[string]bool{
		pipeline.MessagePipeline: {
			pipeline.StepCheck:   ids(checkAdapters),
			pipeline.StepExtract: ids(extractAdapters),
			pipeline.StepVerify:  ids(verifyAdapters),
			pipeline.StepLookup:  ids(lookupAdapters),
			pipeline.StepPredict: ids(predictAdapters),
		},
		pipeline.StatementPipeline: {
			// no adapter to build: the worker only asks whether it's on
			pipeline.StepStatementEmail:    {"mailbox": true},
			pipeline.StepStatementExtract:  ids(statementReaders),
			pipeline.StepStatementFallback: ids(statementReaders),
		},
		pipeline.ReceiptPipeline: {
			pipeline.StepReceiptRead:       ids(receiptReaders),
			pipeline.StepReceiptCategorize: ids(receiptSorters),
		},
	}
}

func ids[P any](b builders[P]) map[string]bool {
	out := make(map[string]bool, len(b))
	for id := range b {
		out[id] = true
	}
	return out
}

// notCipherSteps are steps another service runs; cipher skips them.
var notCipherSteps = map[string]map[pipeline.StepID]bool{
	pipeline.MessagePipeline:   {pipeline.StepCreate: true},        // go-pennywise-api
	pipeline.StatementPipeline: {pipeline.StepStatementSave: true}, // go-pennywise-api
}
