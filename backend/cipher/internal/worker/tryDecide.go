package worker

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/decide"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/factory"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/llmusage"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/memory"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/pipeline"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
)

const (
	tryStepGather = "gather" // what might matter, without a model
	tryStepDecide = "decide"
	tryStepCase   = "case." // and the case's ID

	tryFound     = 8 // payments or purchases for one lookup
	tryPurchases = 3
)

// TryLife is what a person says is going on, for the decide step. Nil: the
// category is chosen the way it is today.
type TryLife struct {
	Events []string // in their own words
	Place  string   // where their phone was, blank when unknown
}

// TryDecided ends a message whose category the decide step chose.
type TryDecided struct {
	Decision *decide.Decision      `json:"decision,omitempty"`
	Verdict  model.MessageVerdict  `json:"verdict"`
	Entities model.MessageEntities `json:"entities"`
	// Payee is the budget's name for it, or the bank's.
	Payee string `json:"payee"`
	// Usual is the settled category, when nothing needed weighing.
	Usual string `json:"usual,omitempty"`
	// Review is why a real one would wait in Review whatever is chosen.
	Review string `json:"review,omitempty"`
}

// TryGathered is what was found before the model was asked.
type TryGathered struct {
	decide.Situation
	// Left are the events too far from the payment to matter.
	Left []decide.Event `json:"left"`
	// Think is false when there is nothing to weigh.
	Think bool `json:"think"`
}

// decided gathers what might matter to the payment in j and has a model weigh it.
func (d TryDeps) decided(ctx context.Context, t Try, life TryLife, j *job.Job) error {
	var p model.MessageEntitiesPayload
	if err := json.Unmarshal(j.Payload, &p); err != nil {
		return err
	}
	end := TryDecided{Verdict: p.Verdict, Entities: p.Entities, Payee: p.Entities.Merchant}
	if end.Review = missingDetails(p.Verdict, p.Entities); end.Review == "" {
		end.Review = messageMismatch(p.Message, p.Entities)
	}
	if end.Review == "" && p.Entities.Currency != "" && p.Entities.Currency != model.BudgetCurrency {
		end.Review = "It isn't in rupees, so enter the amount your bank took."
	}
	var got TryGathered
	if err := d.step(ctx, t, tryStepGather, func(ctx context.Context) (any, error) {
		var err error
		got, err = d.gather(ctx, t, life, p)
		return got, err
	}); err != nil {
		return err
	}
	if got.UsualPayee != "" {
		end.Payee = got.UsualPayee
	}
	if !got.Think {
		end.Usual = got.UsualCategory
		t.Tell(TryStep{Step: tryStepEnd, State: TryDone, Output: end})
		return nil
	}
	if err := d.step(ctx, t, tryStepDecide, func(ctx context.Context) (any, error) {
		decider, ctx, err := d.decider(ctx, t)
		if err != nil {
			return nil, err
		}
		out, err := decide.Run(ctx, decider, tryFinder{d, t}, got.Situation)
		end.Decision = &out
		return out, err
	}); err != nil {
		return err
	}
	t.Tell(TryStep{Step: tryStepEnd, State: TryDone, Output: end})
	return nil
}

func (d TryDeps) decider(ctx context.Context, t Try) (ports.Decider, context.Context, error) {
	if pick, ok := t.Models[tryStepDecide]; ok {
		var err error
		if ctx, err = d.Messages.Pipeline.WithModel(ctx, t.BudgetID, pipeline.StepPredict, factory.Pick{ModelID: pick.ModelID, Adapter: "llm"}); err != nil {
			return nil, ctx, err
		}
	}
	decider, err := d.Messages.Pipeline.Decide(ctx, t.BudgetID)
	return decider, llmusage.WithPurpose(ctx, model.LLMPurposePipelineDecide), err
}

func (d TryDeps) gather(ctx context.Context, t Try, life TryLife, p model.MessageEntitiesPayload) (TryGathered, error) {
	e := toPortEntities(p.Entities)
	msg := toPortMessage(p.Message)
	on := p.Entities.Date
	if on.IsZero() {
		on = time.Now()
	}
	clock := ""
	if on.Hour() != 0 || on.Minute() != 0 {
		clock = on.Format("15:04")
	}
	out := TryGathered{Left: []decide.Event{}, Situation: decide.Situation{
		Payment: decide.Payment{
			Merchant: e.Merchant, Amount: math.Abs(e.Amount), Currency: e.Currency, MoneyIn: p.Verdict.Type == string(ports.CreditTransactionType),
			Day: time.Date(on.Year(), on.Month(), on.Day(), 0, 0, 0, 0, time.UTC), Clock: clock,
			Account: e.Account, Channel: e.Channel, Place: strings.TrimSpace(life.Place), Message: msg.LinesText(),
		},
		Events: []decide.Event{}, Past: []decide.Fact{}, Tags: []string{},
	}}
	for _, text := range life.Events {
		if strings.TrimSpace(text) == "" {
			continue
		}
		if event := decide.ParseEvent(text, out.Payment.Day); event.Matters(out.Payment.Day) {
			out.Events = append(out.Events, event)
		} else {
			out.Left = append(out.Left, event)
		}
	}

	all, err := d.Receipts.Categories.GetAllSimplified(ctx, t.BudgetID)
	if err != nil {
		return out, err
	}
	byName := map[string]*uuid.UUID{}
	for _, c := range all {
		if !model.IsUncategorized(c.Name) {
			out.Categories = append(out.Categories, c)
			byName[c.Name] = &c.ID
		}
	}
	for _, key := range memory.Keys(e) {
		match, err := d.Memory.Match(ctx, t.BudgetID, key)
		if err != nil {
			return out, err
		}
		if match.Place != nil && out.Usual == nil {
			out.Usual, out.UsualPayee, out.UsualCategory = &match.CategoryID, match.Place.PayeeName, match.Place.CategoryName
		}
	}
	past, err := d.Memory.Past(ctx, t.BudgetID, e)
	if err != nil {
		return out, err
	}
	for _, f := range past {
		out.Past = append(out.Past, decide.Fact{Text: f.PayeeName, Day: f.Date, Amount: math.Abs(f.Amount), CategoryID: byName[f.CategoryName], Category: f.CategoryName})
		if out.UsualPayee == "" {
			out.UsualPayee = f.PayeeName
		}
	}
	out.Repeats = decide.RepeatsMonthly(out.Payment, out.Past)

	// By meaning. Without an embedding model these go by spelling, or not at all.
	known, err := d.Memory.Recall(ctx, t.BudgetID, t.UserID, e.Merchant, tryPurchases)
	if err != nil {
		logger.Logger(ctx).Warn("nothing recalled for a payment", "error", err)
	}
	for _, n := range known.Notes {
		if n.Kind == model.MemoryMeaning {
			out.Meanings = append(out.Meanings, n.Body)
		}
	}
	for _, b := range known.Episodes {
		out.Purchases = append(out.Purchases, decide.Fact{Text: b.Summary, Day: b.HappenedOn})
	}
	tags, err := d.Tags.GetAll(ctx, t.BudgetID)
	if err != nil {
		return out, err
	}
	for _, tag := range tags {
		out.Tags = append(out.Tags, tag.Name)
	}
	out.Think = out.NeedsThought()
	return out, nil
}

// tryFinder looks in the budget's own records.
type tryFinder struct {
	d TryDeps
	t Try
}

func (f tryFinder) Find(ctx context.Context, in, words string) ([]decide.Fact, error) {
	found := []decide.Fact{}
	if in == decide.Purchases {
		bought, err := f.d.Memory.Episodes(ctx, model.MemoryEpisodeSearch{BudgetID: f.t.BudgetID, UserID: f.t.UserID, Text: words, Limit: tryFound})
		for _, b := range bought {
			found = append(found, decide.Fact{Text: b.Summary, Day: b.HappenedOn})
		}
		return found, err
	}
	page, err := f.d.Transactions.GetAllNormalized(ctx, f.t.BudgetID, &model.TransactionFilter{Search: &words, NoTransfers: true, Limit: tryFound})
	if err != nil {
		return nil, err
	}
	for _, t := range page.Data {
		day, err := time.Parse(time.DateOnly, string(t.Date))
		if err != nil {
			continue
		}
		fact := decide.Fact{Day: day, Amount: math.Abs(t.Amount), CategoryID: t.CategoryID}
		if t.PayeeName != nil {
			fact.Text = *t.PayeeName
		}
		if t.CategoryName != nil {
			fact.Category = *t.CategoryName
		}
		found = append(found, fact)
	}
	return found, nil
}

// TryCase is how a model did on one made-up case.
type TryCase struct {
	Title     string           `json:"title"`
	Situation decide.Situation `json:"situation"`
	Decision  *decide.Decision `json:"decision,omitempty"`
	Wrong     []string         `json:"wrong"`
	Right     bool             `json:"right"`
}

// TryCasesEnd is the score.
type TryCasesEnd struct {
	Right int `json:"right"`
	Cases int `json:"cases"`
}

// shownAll is a cloud decider that can be shown made-up text in full.
type shownAll interface{ ForMadeUp() ports.Decider }

// Cases has a model decide the made-up cases, one at a time. full shows a cloud
// model everything, since nobody lived them; else it gets the blanks a real
// payment would have.
func (d TryDeps) Cases(ctx context.Context, t Try, full bool) error {
	cases, err := decide.Cases()
	if err != nil {
		return err
	}
	score := TryCasesEnd{Cases: len(cases)}
	for _, c := range cases {
		err := d.step(ctx, t, tryStepCase+c.ID, func(ctx context.Context) (any, error) {
			out := TryCase{Title: c.Title, Situation: c.Situation, Wrong: []string{}}
			decider, ctx, err := d.decider(ctx, t)
			if err != nil {
				return out, err
			}
			if cloud, ok := decider.(shownAll); ok && full {
				decider = cloud.ForMadeUp()
			}
			got, err := decide.Run(ctx, decider, c, c.Situation)
			if err != nil {
				return out, err
			}
			out.Decision, out.Wrong = &got, c.Want.Wrong(got)
			out.Right = len(out.Wrong) == 0
			if out.Right {
				score.Right++
			}
			return out, nil
		})
		// The rest would fail the same way.
		if err != nil && (ctx.Err() != nil || errs.HasCode(err, errs.CodeAIModelUnreachable) || errs.HasCode(err, errs.CodeAIProviderNotConfigured) ||
			errs.HasCode(err, errs.CodeAIModelNotAllowed) || errors.Is(err, context.Canceled)) {
			return err
		}
	}
	t.Tell(TryStep{Step: tryStepEnd, State: TryDone, Output: score})
	return nil
}
