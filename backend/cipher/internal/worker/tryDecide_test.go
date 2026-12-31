package worker

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/decide"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/factory"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/pipeline"
)

// tryDecider files everything in the first category, tagged with the trip.
type tryDecider struct {
	prompts *[]string
	err     error
	open    bool
}

func (d tryDecider) AskJSON(_ context.Context, _, user string, _ json.RawMessage) (string, error) {
	*d.prompts = append(*d.prompts, user)
	return `{"thinking":"it is part of the trip","action":"file","category":1,"tags":["japan"],"event":1,"teaches":"only_this"}`, d.err
}

func (d tryDecider) Hide(texts []string) ([]string, func(string) string) {
	if d.open {
		return texts, func(a string) string { return a }
	}
	return make([]string, len(texts)), func(a string) string { return a }
}

func (tryDecider) CategoryText(text string) string { return text }

func (d tryDecider) ForMadeUp() ports.Decider { d.open = true; return d }

type decidingPipeline struct {
	pickingPipeline
	decider ports.Decider
}

func (p decidingPipeline) Decide(context.Context, uuid.UUID) (ports.Decider, error) {
	return p.decider, nil
}

type tryBudget struct{}

func (tryBudget) GetAll(context.Context, uuid.UUID) ([]model.Tag, error) {
	return []model.Tag{{Name: "Office"}}, nil
}

func (tryBudget) GetAllNormalized(context.Context, uuid.UUID, *model.TransactionFilter) (model.PaginatedResponse[model.Transaction], error) {
	return model.PaginatedResponse[model.Transaction]{}, nil
}

func decideDeps(decider tryDecider) (TryDeps, map[pipeline.StepID]uuid.UUID) {
	picked := map[pipeline.StepID]uuid.UUID{}
	deps, _ := tryDeps(decidingPipeline{pickingPipeline{fakePipeline{
		checker:   &fakeChecker{verdict: ports.TxnVerdict{IsTransaction: true, Type: "debit"}},
		extractor: fakeExtractor{}, verifier: channelVerifier{},
	}, picked}, decider})
	deps.Receipts.Categories = tryCategories{id: deps.Memory.Store.(tryStore).food}
	deps.Transactions, deps.Tags = tryBudget{}, tryBudget{}
	return deps, picked
}

func TestAnAgentWeighsWhatIsGoingOn(t *testing.T) {
	var prompts []string
	deps, picked := decideDeps(tryDecider{prompts: &prompts, open: true})
	sms := model.ReceivedMessage{Source: "sms", Provider: "try", ExternalID: "1", Body: "Rs 120 spent at Cafe on 08-11-26"}
	run := func(life *TryLife) (steps []TryStep) {
		require.NoError(t, deps.Message(context.Background(), Try{
			BudgetID: uuid.New(), UserID: uuid.New(), Models: map[string]factory.Pick{tryStepDecide: {ModelID: uuid.New()}}, Tell: told(&steps),
		}, sms, nil, life))
		return steps
	}

	steps := run(&TryLife{Events: []string{"trip to japan 5/11 to 12/11 2026", " ", "ladakh in june 2025"}, Place: "Tokyo"})
	require.Equal(t, []string{"check done", "extract done", "verify done", "gather done", "decide done", "end done"}, names(steps))
	got := steps[3].Output.(TryGathered)
	require.Len(t, got.Events, 1)
	require.Len(t, got.Left, 1, "an old trip has nothing to do with it")
	require.NotNil(t, got.Usual)
	require.Equal(t, []string{"Office"}, got.Tags)
	require.Contains(t, prompts[0], "this payment is on day 4 of 8")
	require.Contains(t, prompts[0], "where their phone was: Tokyo")
	require.Contains(t, prompts[0], "They have settled on category 1 for it.")
	require.Contains(t, picked, pipeline.StepPredict)
	end := steps[5].Output.(TryDecided)
	require.Equal(t, "Food", end.Decision.CategoryName)
	require.Equal(t, []decide.Tag{{Name: "Japan", New: true}}, end.Decision.Tags)
	require.Equal(t, "Cafe", end.Payee)
	require.Empty(t, end.Review)

	// A payee people settled, and nothing going on: no model is asked.
	prompts = nil
	steps = run(&TryLife{})
	require.Equal(t, "end done", names(steps)[4])
	require.Equal(t, "Food", steps[4].Output.(TryDecided).Usual)
	require.Empty(t, prompts)
}

func TestTheMadeUpCases(t *testing.T) {
	for _, full := range []bool{true, false} {
		var prompts []string
		deps, _ := decideDeps(tryDecider{prompts: &prompts})
		var steps []TryStep
		require.NoError(t, deps.Cases(context.Background(), Try{BudgetID: uuid.New(), Tell: told(&steps)}, full))
		require.Len(t, steps, 21)
		require.Equal(t, full, strings.Contains(strings.Join(prompts, ""), "MCDONALDS"))
		score := steps[20].Output.(TryCasesEnd)
		require.Equal(t, 20, score.Cases)
		require.Less(t, score.Right, 8, "always giving one answer doesn't do well")
		first := steps[0].Output.(TryCase)
		require.False(t, first.Right)
		require.Contains(t, first.Wrong[0], "it belongs in Travel")
	}

	// With the server off, the other nineteen aren't tried.
	var prompts []string
	deps, _ := decideDeps(tryDecider{prompts: &prompts, err: errs.New(errs.CodeAIModelUnreachable, "off")})
	var steps []TryStep
	require.Error(t, deps.Cases(context.Background(), Try{BudgetID: uuid.New(), Tell: told(&steps)}, false))
	require.Len(t, steps, 1)
}
