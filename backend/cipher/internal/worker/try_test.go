package worker

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/factory"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/memory"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/pipeline"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

// tryStore remembers a shop and some things. It has no other method, so a try
// that called one, such as one that writes, would panic.
type tryStore struct {
	repository.MemoryRepository
	food uuid.UUID
}

func (s tryStore) FeedbackAbout(_ context.Context, _ uuid.UUID, about model.MemorySubject) ([]model.MemoryFeedback, error) {
	if about.Kind != model.MemoryMerchant {
		return nil, nil
	}
	return []model.MemoryFeedback{{UserID: uuid.New(), Kind: model.MemoryMerchant, SubjectKey: about.Key, CategoryID: &s.food, PayeeID: new(uuid.New())}}, nil
}

func (tryStore) Place(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (model.MemoryPlace, error) {
	return model.MemoryPlace{PayeeName: "Cafe", CategoryName: "Food", Usable: true}, nil
}

func (tryStore) Past(context.Context, uuid.UUID, string, int) ([]model.MemoryPast, error) {
	return []model.MemoryPast{{PayeeName: "Cafe", CategoryName: "Food", Amount: -120, Date: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)}}, nil
}

func (tryStore) Things(context.Context, uuid.UUID, int) ([]string, error) {
	return []string{"lamp"}, nil
}

func (s tryStore) Search(_ context.Context, q model.MemorySearch) (model.MemoryRecall, error) {
	lamp := model.MemoryFeedback{Subject: "lamp", SubjectKey: "lamp", CategoryID: &s.food}
	if q.Text == "lamp" {
		return model.MemoryRecall{Notes: []model.MemoryNote{{Kind: model.MemoryCategory, SubjectKey: "lamp", CategoryID: &s.food}}}, nil
	}
	return model.MemoryRecall{Answers: []model.MemoryFeedback{lamp}}, nil
}

func (tryStore) Alike(_ context.Context, q model.MemorySearch) ([]model.MemoryAlike, error) {
	return []model.MemoryAlike{
		{Layer: model.MemoryLayerFeedback, Text: "far", Embedded: "far", Score: 0.9, ByMeaning: q.Vector != nil && q.Vector.Model == "usual"},
		{Layer: model.MemoryLayerFeedback, Text: "near", Embedded: "near", Score: 0.1, ByMeaning: q.Vector != nil && q.Vector.Model == "usual"},
	}, nil
}

type tryEmbedder struct {
	err  error
	made *int
}

func (e tryEmbedder) Embed(_ context.Context, _ uuid.UUID, _ string) (*model.MemoryVector, error) {
	if e.err != nil {
		return nil, e.err
	}
	*e.made++
	return &model.MemoryVector{Model: "usual", Values: []float64{1, 0}}, nil
}

type tryModels struct{}

func (tryModels) ListUsableForBudget(context.Context, uuid.UUID, ...model.LLMModelKind) ([]model.UserLLMModel, error) {
	return nil, nil
}

type pickingPipeline struct {
	fakePipeline
	picked map[pipeline.StepID]uuid.UUID
}

func (p pickingPipeline) WithModel(ctx context.Context, _ uuid.UUID, step pipeline.StepID, pick factory.Pick) (context.Context, error) {
	p.picked[step] = pick.ModelID
	return ctx, nil
}

func tryDeps(p factory.MessagePipeline) (TryDeps, *int) {
	made := 0
	return TryDeps{
		Messages: MessageDeps{Pipeline: p},
		Memory:   memory.Merchants{Service: memory.Service{Store: tryStore{food: uuid.New()}, Embedder: tryEmbedder{made: &made}}},
		Models:   tryModels{},
	}, &made
}

func told(steps *[]TryStep) func(TryStep) {
	return func(s TryStep) {
		if s.State != TryRunning {
			*steps = append(*steps, s)
		}
	}
}

func names(steps []TryStep) (out []string) {
	for _, s := range steps {
		out = append(out, s.Step+" "+string(s.State))
	}
	return out
}

func TestTryingAMessage(t *testing.T) {
	debit := &fakeChecker{verdict: ports.TxnVerdict{IsTransaction: true, Type: "debit"}}
	sms := model.ReceivedMessage{Source: "sms", Provider: "try", ExternalID: "1", Body: "Rs 120 spent at Cafe"}
	for name, tt := range map[string]struct {
		pipeline fakePipeline
		want     []string
		next     string
		outcome  model.MessageOutcome
	}{
		"remembered": {
			fakePipeline{checker: debit, extractor: fakeExtractor{}, verifier: channelVerifier{}, memory: fakeMemory{found: true}},
			[]string{"check done", "extract done", "verify done", "lookup done", "end done"}, model.JobTypeTransactionCreate, "",
		},
		"predicted": {
			fakePipeline{checker: debit, extractor: fakeExtractor{}, verifier: channelVerifier{}, memory: fakeMemory{}, predictor: fakePredictor{category: "Food"}},
			[]string{"check done", "extract done", "verify done", "lookup done", "predict done", "end done"}, model.JobTypeTransactionCreate, "",
		},
		"not a payment": {
			fakePipeline{checker: &fakeChecker{}}, []string{"check done", "end done"}, model.JobTypePipelineReport, model.MessageOutcomeNotTransaction,
		},
		"a step that fails is the last": {
			fakePipeline{checker: debit, extractor: fakeExtractor{err: errs.New(errs.CodeAIProviderNotConfigured, "none")}},
			[]string{"check done", "extract failed"}, "", "",
		},
		"a server that is off": {
			fakePipeline{checker: &fakeChecker{err: errs.New(errs.CodeAIModelUnreachable, "off")}}, []string{"check failed"}, "", "",
		},
	} {
		t.Run(name, func(t *testing.T) {
			picked := pickingPipeline{tt.pipeline, map[pipeline.StepID]uuid.UUID{}}
			deps, _ := tryDeps(picked)
			broker := &fakeBroker{}
			deps.Messages.Broker = broker
			chosen := uuid.New()
			var steps []TryStep
			_ = deps.Message(context.Background(), Try{
				BudgetID: uuid.New(), UserID: uuid.New(), Models: map[string]factory.Pick{"check": {ModelID: chosen}}, Tell: told(&steps),
			}, sms, nil, nil)

			require.Equal(t, tt.want, names(steps))
			require.Empty(t, broker.got, "nothing may reach the real queue")
			require.Equal(t, map[pipeline.StepID]uuid.UUID{pipeline.StepCheck: chosen}, picked.picked)
			last := steps[len(steps)-1]
			if tt.next == "" {
				require.NotEmpty(t, last.Error)
				return
			}
			end := last.Output.(TryEnd)
			require.Equal(t, tt.next, end.Next)
			require.Equal(t, tt.outcome, end.Outcome)
			if tt.next == model.JobTypeTransactionCreate {
				require.Equal(t, "Food", end.Prediction.CategoryName)
				looked := steps[3].Output.(TryLookup)
				require.Equal(t, "CARD | CAFE", looked.Names[0].Name)
				require.Equal(t, "Food", looked.Names[0].Settled)
				require.Equal(t, TryPast{Payee: "Cafe", Category: "Food", Date: "2026-11-01", Amount: 120}, looked.Names[0].Past[0])
			}
		})
	}
}

type channelVerifier struct{}

func (channelVerifier) Verify(context.Context, ports.Message, ports.ExtractedEntities) (ports.VerifyResult, error) {
	return ports.VerifyResult{Valid: true, Confidence: 1, Channel: "CARD"}, nil
}

type trySorter struct{ asked *[]ports.PastAnswer }

func (trySorter) SortReceipt(_ context.Context, r model.Receipt, _ []model.CategorySimplified, _ []string) (model.Receipt, error) {
	for i := range r.Items {
		r.Items[i].What = r.Items[i].Name
	}
	return r, nil
}

func (s trySorter) SortLikeBefore(
	_ context.Context, items []model.ReceiptItem, _ []model.CategorySimplified, past []ports.PastAnswer,
) ([]ports.ReceiptPick, error) {
	*s.asked = past
	return []ports.ReceiptPick{{CategoryID: &past[0].To, Like: &past[0]}}, nil
}

type tryReceiptPipeline struct {
	factory.ReceiptPipeline
	sorter ports.ReceiptSorter
}

func (p tryReceiptPipeline) Sort(context.Context, uuid.UUID) (ports.ReceiptSorter, error) {
	return p.sorter, nil
}

type tryCategories struct {
	repository.CategoryRepository
	id uuid.UUID
}

func (c tryCategories) GetAllSimplified(context.Context, uuid.UUID) ([]model.CategorySimplified, error) {
	return []model.CategorySimplified{{ID: c.id, Name: "Food"}}, nil
}

func TestTryingAReceipt(t *testing.T) {
	deps, made := tryDeps(nil)
	food := deps.Memory.Store.(tryStore).food
	var past []ports.PastAnswer
	deps.Receipts = ReceiptDeps{Pipeline: tryReceiptPipeline{sorter: trySorter{&past}}, Categories: tryCategories{id: food}}
	var steps []TryStep
	err := deps.Receipt(context.Background(), Try{BudgetID: uuid.New(), Tell: told(&steps)}, nil, model.Receipt{
		Currency: "INR", Total: 700, Items: []model.ReceiptItem{{Name: "lamp", Amount: 500}, {Name: "bulb", Amount: 200}},
	})
	require.NoError(t, err)
	require.Equal(t, []string{"categorize done", "remember done", "again done", "end done"}, names(steps))
	require.Equal(t, 2, *made, "each item is embedded once")
	require.Equal(t, []TryPick{{Item: "bulb", CategoryID: &food, Like: "lamp"}}, steps[2].Output, "a lamp was filed before, so only the bulb is asked about")
	end := steps[3].Output.(TryReceiptEnd)
	require.Empty(t, end.Split.Problem)
	require.Equal(t, 700.0, end.Split.Parts[0].Amount)
}

func TestTryingWords(t *testing.T) {
	run := func(deps TryDeps, models map[string]factory.Pick) (steps []TryStep) {
		_ = deps.Words(context.Background(), Try{BudgetID: uuid.New(), Models: models, Tell: told(&steps)}, "lamp")
		return steps
	}
	deps, _ := tryDeps(nil)
	steps := run(deps, nil)
	require.Equal(t, []string{"embed done", "alike done"}, names(steps))
	require.Equal(t, TryVector{Text: "lamp", Model: "usual", Size: 2, Numbers: []float64{1, 0}}, steps[0].Output)
	require.Equal(t, "far", steps[1].Output.([]model.MemoryAlike)[0].Text)

	// Another model's vectors can't be compared with the saved ones.
	deps.EmbedWith = func(_ context.Context, _, _ uuid.UUID, text string) (*model.MemoryVector, error) {
		return &model.MemoryVector{Model: "other", Values: map[string][]float64{"lamp": {1, 0}, "near": {1, 0}, "far": {0, 1}}[text]}, nil
	}
	found := run(deps, map[string]factory.Pick{tryStepEmbed: {ModelID: uuid.New()}})[1].Output.([]model.MemoryAlike)
	require.Equal(t, "near", found[0].Text)
	require.InDelta(t, 1, found[0].Score, 1e-9)
	require.True(t, found[0].ByMeaning)

	// With its server off, memory goes by spelling, and so does this.
	deps.Memory.Embedder = tryEmbedder{err: errs.New(errs.CodeAIModelUnreachable, "off")}
	steps = run(deps, nil)
	require.Equal(t, []string{"embed failed", "alike done"}, names(steps))
	require.False(t, steps[1].Output.([]model.MemoryAlike)[0].ByMeaning)
}

func TestATryStepIsPlainJSON(t *testing.T) {
	line, err := json.Marshal(TryStep{Step: "lookup", State: TryDone, Output: TryLookup{Names: []TryMerchant{}}})
	require.NoError(t, err)
	require.JSONEq(t, `{"step":"lookup","state":"done","output":{"names":[]}}`, string(line))
}
