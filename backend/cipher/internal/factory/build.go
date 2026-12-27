package factory

import (
	"context"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/pipeline"
)

// builders are the adapters cipher can run for one step, by the adapter ID the
// pipeline file uses. P is the port the step returns.
type builders[P any] map[string]func(deps Deps, attempt pipeline.Attempt) (P, error)

// buildStep turns a step's attempts into the adapter to run: the only one, or
// a chain when fallback gave it several. A model that can't be built (a broken
// key, say) is skipped so the others can still run.
func buildStep[P any](
	ctx context.Context,
	src stepSource,
	budgetID uuid.UUID,
	stepID pipeline.StepID,
	adapters builders[P],
	chain func([]chainLink[P]) P,
) (P, error) {
	log := logger.Logger(ctx).With("pipeline", src.pipeline.ID, "step", stepID, "budgetId", budgetID)
	var zero P

	attempts, err := src.attempts(ctx, budgetID, stepID)
	if err != nil {
		return zero, err
	}

	var links []chainLink[P]
	var buildErr error
	for _, attempt := range attempts {
		name := describeAttempt(attempt)
		log.Debug("building adapter", "attempt", name, "maxTokens", attempt.MaxTokens)
		link, err := build(src.deps, adapters, stepID, attempt)
		if err != nil {
			log.Warn("skipping model", "attempt", name, "error", err)
			buildErr = err
			continue
		}
		links = append(links, chainLink[P]{name: name, model: attemptModel(attempt), port: link})
	}

	switch len(links) {
	case 0:
		log.Error("no adapter could be built", "attempts", describeAttempts(attempts), "error", buildErr)
		return zero, buildErr
	case 1:
		log.Info("step ready", "runs", links[0].name)
		return links[0].port, nil
	default:
		log.Info("step ready with fallback", "runs", linkNames(links))
		return chain(links), nil
	}
}

// build makes the adapter an attempt names.
func build[P any](deps Deps, adapters builders[P], stepID pipeline.StepID, attempt pipeline.Attempt) (P, error) {
	b, ok := adapters[attempt.Adapter]
	if !ok {
		var zero P
		return zero, errs.New(errs.CodeAdapterNotConfigured, "unknown adapter for %s step %q", stepID, attempt.Adapter)
	}
	return b(deps, attempt)
}
