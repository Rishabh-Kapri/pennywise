package worker

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/factory"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/llmusage"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/memory"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/progress"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/jobrunner"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/pipeline"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/receipt"
)

// Trying something out runs the pipelines' own steps on made-up input and shows
// what each did. No job is queued: the steps hand their next job to a queue in
// memory, which only this reads. Nothing is learned: Memory must be read only.
// The model calls are real, so llm_usage counts them like any other.

const (
	// tryAlike is how many remembered things are shown beside a search.
	tryAlike = 8
	// tryOtherModel is how many things are embedded again, on the spot, to
	// compare a model that isn't the one memory uses.
	tryOtherModel = 40
	// tryNumbers is how much of a vector is shown.
	tryNumbers = 8
)

// TryDeps is what trying things out runs with.
type TryDeps struct {
	Messages MessageDeps // its Broker isn't used
	Receipts ReceiptDeps // only Pipeline, Pages and Categories are used
	// Statements' Broker isn't used. Saved passwords are only read.
	Statements StatementDeps
	Memory     memory.Merchants
	// Transactions and Tags are only read, for the decide step.
	Transactions interface {
		GetAllNormalized(ctx context.Context, budgetID uuid.UUID, filter *model.TransactionFilter) (model.PaginatedResponse[model.Transaction], error)
	}
	Tags interface {
		GetAll(ctx context.Context, budgetID uuid.UUID) ([]model.Tag, error)
	}
	// EmbedWith embeds with a picked model instead of the budget's.
	EmbedWith func(ctx context.Context, budgetID, modelID uuid.UUID, text string) (*model.MemoryVector, error)
	Models    interface {
		ListUsableForBudget(ctx context.Context, budgetID uuid.UUID, kinds ...model.LLMModelKind) ([]model.UserLLMModel, error)
	}
}

// Try is one run: whose it is, the model picked for each step, and who is told.
type Try struct {
	BudgetID, UserID uuid.UUID
	// Models are by the step's name here: statement steps are "statement.extract".
	Models map[string]factory.Pick
	Tell   func(TryStep)
}

// TryFile is a file to read. As says what it is; blank asks a model.
type TryFile struct {
	Data     []byte
	As       ports.FileKind
	Password string
	// BankCSV is the bank's own export of the same statement, to check the
	// reading against. Nil when there is none.
	BankCSV []byte
}

type TryState string

const (
	TryRunning TryState = "running"
	TryDone    TryState = "done"
	TryFailed  TryState = "failed"
)

// The steps that aren't in a pipeline file.
const (
	tryStepRemember = "remember" // what memory knows about each item
	tryStepAgain    = "again"    // the sorter, shown similar past answers
	tryStepEmbed    = "embed"
	tryStepAlike    = "alike"
	tryStepEnd      = "end"

	tryStepIdentify  = "identify" // what kind of file it is
	tryStepStatement = "statement.extract"
	tryStepReread    = "statement.fallback"
	tryStepCompare   = "compare" // with the bank's own CSV
)

// TryStep is told twice: when the step starts, and when it is over.
type TryStep struct {
	Step  string   `json:"step"`
	State TryState `json:"state"`
	Ms    int64    `json:"ms,omitempty"`
	// Doing is what a running step is at, like "reading pages 2 of 5".
	Doing  string `json:"doing,omitempty"`
	Output any    `json:"output,omitempty"`
	// Error is what went wrong, in words for the user.
	Error string    `json:"error,omitempty"`
	Calls []TryCall `json:"calls,omitempty"`
}

// TryCall is one model call of a step.
type TryCall struct {
	llmusage.Watched
	Cloud bool `json:"cloud"`
}

// step runs do as one step and tells of it.
func (d TryDeps) step(ctx context.Context, t Try, id string, do func(context.Context) (any, error)) error {
	t.Tell(TryStep{Step: id, State: TryRunning})
	ctx = progress.With(ctx, func(s progress.Step) {
		doing := s.Name
		if s.Total > 0 {
			doing = fmt.Sprintf("%s, %d of %d done", s.Name, s.Current, s.Total)
		}
		t.Tell(TryStep{Step: id, State: TryRunning, Doing: doing})
	})
	var calls []TryCall
	started := time.Now()
	out, err := do(llmusage.WithWatch(ctx, func(w llmusage.Watched) { calls = append(calls, TryCall{Watched: w}) }))
	told := TryStep{Step: id, State: TryDone, Ms: time.Since(started).Milliseconds(), Output: out, Calls: d.where(ctx, t.BudgetID, calls)}
	if err != nil {
		logger.Logger(ctx).Warn("a tried step failed", "step", id, "status", errs.StatusOf(err))
		told.State, told.Error = TryFailed, tryProblem(err)
		if told.Error == "" {
			told.Error = "This step failed before any model was asked."
			if len(calls) > 0 {
				told.Error = "This step failed. What the model was sent and answered is below."
			}
		}
	}
	t.Tell(told)
	return err
}

// where fills in which calls left the owner's own server.
func (d TryDeps) where(ctx context.Context, budgetID uuid.UUID, calls []TryCall) []TryCall {
	if len(calls) == 0 {
		return nil
	}
	models, err := d.Models.ListUsableForBudget(ctx, budgetID)
	for i := range calls {
		at := slices.IndexFunc(models, func(m model.UserLLMModel) bool { return m.ID == calls[i].ModelID })
		calls[i].Cloud = err != nil || at < 0 || !models[at].Local()
	}
	return calls
}

// tryProblem says what went wrong in words for the user, blank when nothing
// written for them is known.
func tryProblem(err error) string {
	var e *errs.Error
	switch {
	case errs.HasCode(err, errs.CodeAIModelUnreachable):
		return "Your AI server isn't answering."
	case errs.HasCode(err, errs.CodeAIProviderNotConfigured):
		return "No AI model is set up for this step. Add one in Settings → AI."
	case errs.HasCode(err, errs.CodeStatementPasswordRequired):
		return "This PDF is locked. Type its password, or save it on the account."
	case errs.HasCode(err, errs.CodeAIModelNotAllowed):
		return "The model's privacy settings don't allow this step."
	case errors.Is(err, context.DeadlineExceeded):
		return "The model took too long to answer."
	case errors.As(err, &e) && e.Code == errs.CodeInvalidArgument:
		return e.Message
	case strings.Contains(err.Error(), "token limit"):
		return "The model's reply was cut off."
	}
	return fileProblem(err)
}

// fileProblem is why a file couldn't be read. These reasons are our own words,
// or the first line of what the PDF tools said.
func fileProblem(err error) string {
	for err != nil {
		var e *errs.Error
		if !errors.As(err, &e) {
			return ""
		}
		if e.Code == errs.CodeStatementExtractFailed && e.Message != "" {
			return strings.ToUpper(e.Message[:1]) + strings.TrimSuffix(e.Message[1:], ".") + "."
		}
		err = e.Err
	}
	return ""
}

// memoryQueue keeps the job a step queues next instead of queueing it.
type memoryQueue struct {
	job.Broker
	next *job.Job
}

func (q *memoryQueue) Enqueue(_ context.Context, jobType string, payload []byte, opts ...job.EnqueueOption) (job.EnqueueResult, error) {
	o, err := job.ResolveEnqueueOptions(jobType, payload, opts...)
	if err != nil {
		return job.EnqueueResult{}, err
	}
	q.next = tryJob(jobType, payload, o.BudgetID)
	return job.EnqueueResult{JobID: q.next.ID}, nil
}

// tryJob has one attempt, so a step that fails says how it would end.
func tryJob(jobType string, payload []byte, budgetID *uuid.UUID) *job.Job {
	return &job.Job{ID: uuid.New(), BudgetID: budgetID, Type: jobType, Payload: payload, Attempt: 1, MaxAttempts: 1, CreatedAt: time.Now()}
}

// TryEnd is what would become of a message.
type TryEnd struct {
	// Next is the job that would do it, such as transaction.create.
	Next    string               `json:"next"`
	Outcome model.MessageOutcome `json:"outcome,omitempty"`
	Reason  string               `json:"reason,omitempty"`
	// Source is memory or predictor, for a payment that would be added.
	Verdict    *model.MessageVerdict    `json:"verdict,omitempty"`
	Entities   *model.MessageEntities   `json:"entities,omitempty"`
	Prediction *model.MessagePrediction `json:"prediction,omitempty"`
}

// TryLookup is what the lookup step found, and what memory holds behind it.
type TryLookup struct {
	Found *ports.PredictionResult `json:"found,omitempty"`
	Names []TryMerchant           `json:"names"`
}

// TryMerchant is one name the payment's merchant is looked up by.
type TryMerchant struct {
	Name string `json:"name"` // "CHANNEL | MERCHANT"
	// Known: people answered about it. Settled is where those answers agree.
	Known   bool      `json:"known"`
	Settled string    `json:"settled,omitempty"`
	Past    []TryPast `json:"past"`
}

type TryPast struct {
	Payee    string              `json:"payee"`
	Category string              `json:"category"`
	Date     string              `json:"date"`
	Amount   float64             `json:"amount,omitempty"`
	Applies  model.MemoryApplies `json:"applies,omitempty"`
}

// Message runs a bank message through the message pipeline, up to where it
// would be saved. file is the email's PDF, read when the check says that the
// email is a statement. With life, a model weighs what is going on instead of
// memory answering or predict choosing.
func (d TryDeps) Message(ctx context.Context, t Try, msg model.ReceivedMessage, file *TryFile, life *TryLife) error {
	queue := &memoryQueue{}
	deps := d.Messages
	// Someone who turned statement emails off may well be trying them here.
	deps.StatementSteps = nil
	deps.Broker = queue
	steps := map[string]struct {
		id  pipeline.StepID
		run jobrunner.HandlerFunc
	}{
		model.JobTypeMessageReceived: {pipeline.StepCheck, messageReceived(deps)},
		model.JobTypeMessageExtract:  {pipeline.StepExtract, messageExtract(deps)},
		model.JobTypeMessageVerify:   {pipeline.StepVerify, messageVerify(deps)},
		model.JobTypeMessageLookup:   {pipeline.StepLookup, messageLookup(deps)},
		model.JobTypeMessagePredict:  {pipeline.StepPredict, messagePredict(deps)},
	}
	payload, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	j := tryJob(model.JobTypeMessageReceived, payload, &t.BudgetID)
	for {
		s, ok := steps[j.Type]
		if life != nil && (s.id == pipeline.StepLookup || s.id == pipeline.StepPredict) {
			return d.decided(ctx, t, *life, j)
		}
		if !ok {
			if file != nil && reportsStatement(j) {
				return d.statement(ctx, t, *file)
			}
			return tellEnd(t, j)
		}
		queue.next = nil
		var shown ports.PastShown
		err := d.step(ctx, t, string(s.id), func(ctx context.Context) (any, error) {
			ctx = ports.WithPastShown(ctx, func(p ports.PastShown) { shown = p })
			if picked, ok := t.Models[string(s.id)]; ok {
				var err error
				if ctx, err = deps.Pipeline.WithModel(ctx, t.BudgetID, s.id, picked); err != nil {
					return nil, err
				}
			}
			raw, err := s.run(ctx, j)
			if err != nil {
				return nil, err
			}
			if failed := stepFailure(queue.next); failed != nil {
				return nil, failed
			}
			var res struct {
				Output json.RawMessage `json:"output"`
			}
			if err := json.Unmarshal(raw, &res); err != nil {
				return nil, err
			}
			switch s.id {
			case pipeline.StepLookup:
				return d.lookedUp(ctx, t.BudgetID, j, res.Output)
			case pipeline.StepPredict:
				return predicted(res.Output, shown)
			}
			return res.Output, nil
		})
		if err != nil || queue.next == nil {
			return err
		}
		j = queue.next
	}
}

// stepFailure is what stopped a step that ended by parking the message, nil
// when the step worked.
func stepFailure(next *job.Job) error {
	if next == nil || next.Type != model.JobTypePipelineReport {
		return nil
	}
	var p model.PipelineReportPayload
	if err := json.Unmarshal(next.Payload, &p); err != nil {
		return err
	}
	if p.Review == nil || p.Review.Reason != model.ReviewReasonStepFailed {
		return nil
	}
	return errs.New(errs.CodeInvalidArgument, "%s", p.Reason)
}

func tellEnd(t Try, j *job.Job) error {
	end := TryEnd{Next: j.Type}
	switch j.Type {
	case model.JobTypePipelineReport:
		var p model.PipelineReportPayload
		if err := json.Unmarshal(j.Payload, &p); err != nil {
			return err
		}
		end.Outcome, end.Reason = p.Outcome, p.Reason
	case model.JobTypeTransactionCreate:
		var p model.TransactionCreatePayload
		if err := json.Unmarshal(j.Payload, &p); err != nil {
			return err
		}
		end.Verdict, end.Entities, end.Prediction = &p.Verdict, &p.Entities, &p.Prediction
	}
	t.Tell(TryStep{Step: tryStepEnd, State: TryDone, Output: end})
	return nil
}

// lookedUp adds to the lookup's own answer what memory holds about each name.
func (d TryDeps) lookedUp(ctx context.Context, budgetID uuid.UUID, j *job.Job, output json.RawMessage) (any, error) {
	var p model.MessageEntitiesPayload
	if err := json.Unmarshal(j.Payload, &p); err != nil {
		return nil, err
	}
	var got lookupOutput
	if err := json.Unmarshal(output, &got); err != nil {
		return nil, err
	}
	out := TryLookup{Found: got.Match, Names: []TryMerchant{}}
	for _, key := range memory.Keys(toPortEntities(p.Entities)) {
		m := TryMerchant{Name: key, Past: []TryPast{}}
		match, err := d.Memory.Match(ctx, budgetID, key)
		if err != nil {
			return nil, err
		}
		m.Known = match.Known
		if match.Place != nil {
			m.Settled = match.Place.CategoryName
		}
		past, err := d.Memory.Store.Past(ctx, budgetID, key, tryAlike)
		if err != nil {
			return nil, err
		}
		m.Past = append(m.Past, tryPasts(past)...)
		out.Names = append(out.Names, m)
	}
	return out, nil
}

func tryPasts(past []model.MemoryPast) []TryPast {
	out := make([]TryPast, len(past))
	for i, p := range past {
		out[i] = TryPast{p.PayeeName, p.CategoryName, p.Date.Format(time.DateOnly), math.Abs(p.Amount), p.Applies}
	}
	return out
}

// TryPredict is what predict answered, and the earlier payments it was shown.
type TryPredict struct {
	ports.PredictionResult
	Choices []TryPast   `json:"choices,omitempty"`
	People  *TryHistory `json:"people,omitempty"`
}

// TryHistory is where UPI payments to people of From to To rupees went.
type TryHistory struct {
	From   float64             `json:"from"`
	To     float64             `json:"to"`
	Months int                 `json:"months"`
	Groups []ports.PeopleShown `json:"groups"`
}

func predicted(output json.RawMessage, shown ports.PastShown) (any, error) {
	var out TryPredict
	if err := json.Unmarshal(output, &out.PredictionResult); err != nil {
		return nil, err
	}
	out.Choices = tryPasts(shown.Choices)
	if len(shown.People) > 0 {
		out.People = &TryHistory{From: shown.From, To: shown.To, Months: shown.Months, Groups: shown.People}
	}
	return out, nil
}

// TryVector is what an embedding model made of a text.
type TryVector struct {
	Text  string `json:"text"`
	Model string `json:"model,omitempty"` // blank: there is none, so only spelling is compared
	Size  int    `json:"size,omitempty"`
	// Numbers are the first few of them.
	Numbers []float64 `json:"numbers,omitempty"`
}

func shownVector(text string, v *model.MemoryVector) TryVector {
	if v == nil {
		return TryVector{Text: text}
	}
	return TryVector{Text: text, Model: v.Model, Size: len(v.Values), Numbers: v.Values[:min(len(v.Values), tryNumbers)]}
}

// Words embeds a text and ranks what is remembered by how alike it is.
func (d TryDeps) Words(ctx context.Context, t Try, text string) error {
	other, picked := t.Models[tryStepEmbed]
	embed := func(ctx context.Context, text string) (*model.MemoryVector, error) {
		if picked {
			return d.EmbedWith(ctx, t.BudgetID, other.ModelID, text)
		}
		return d.Memory.Embedder.Embed(ctx, t.BudgetID, text)
	}
	var vector *model.MemoryVector
	err := d.step(ctx, t, tryStepEmbed, func(ctx context.Context) (any, error) {
		var err error
		vector, err = embed(ctx, text)
		return shownVector(text, vector), err
	})
	if err != nil && picked {
		return err
	}
	// Without an embedding, memory goes by spelling. So does this.
	return d.step(ctx, t, tryStepAlike, func(ctx context.Context) (any, error) {
		limit := tryAlike
		if picked {
			limit = tryOtherModel
		}
		found, err := d.Memory.Store.Alike(ctx, model.MemorySearch{BudgetID: t.BudgetID, UserID: t.UserID, Text: text, Vector: vector, Limit: limit})
		if err != nil || !picked {
			return emptyNotNull(found), err
		}
		for i := range found {
			if found[i].ByMeaning {
				continue
			}
			v, err := embed(ctx, found[i].Embedded)
			if err != nil {
				return nil, err
			}
			found[i].Score, found[i].ByMeaning = cosine(vector.Values, v.Values), true
		}
		slices.SortStableFunc(found, func(a, b model.MemoryAlike) int { return cmp.Compare(b.Score, a.Score) })
		return emptyNotNull(found[:min(len(found), tryAlike)]), nil
	})
}

func emptyNotNull[T any](list []T) []T {
	if list == nil {
		return []T{}
	}
	return list
}

func cosine(a, b []float64) float64 {
	var dot, na, nb float64
	for i := range min(len(a), len(b)) {
		dot += a[i] * b[i]
		na += a[i] * a[i]
		nb += b[i] * b[i]
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / math.Sqrt(na*nb)
}

// TryItem is what memory knows about one item of a receipt.
type TryItem struct {
	Item   string              `json:"item"`
	Vector TryVector           `json:"vector"`
	Alike  []model.MemoryAlike `json:"alike"`
}

// TryPick is where an item was put by going by a similar thing.
type TryPick struct {
	Item       string     `json:"item"`
	CategoryID *uuid.UUID `json:"categoryId,omitempty"`
	Like       string     `json:"like,omitempty"`
	Disputed   bool       `json:"disputed,omitempty"`
}

// TryReceiptEnd is the receipt as it would be shown on its payment.
type TryReceiptEnd struct {
	Receipt model.Receipt           `json:"receipt"`
	Split   model.ReceiptSuggestion `json:"split"`
}

// Receipt reads files, or takes typed when there are none, and sorts the items
// the way an attached receipt's are.
func (d TryDeps) Receipt(ctx context.Context, t Try, files [][]byte, typed model.Receipt) error {
	with := func(ctx context.Context, step pipeline.StepID) (context.Context, error) {
		if picked, ok := t.Models[string(step)]; ok {
			return d.Receipts.Pipeline.WithModel(ctx, t.BudgetID, step, picked)
		}
		return ctx, nil
	}
	read := typed
	if len(files) > 0 {
		if err := d.step(ctx, t, string(pipeline.StepReceiptRead), func(ctx context.Context) (any, error) {
			ctx, err := with(ctx, pipeline.StepReceiptRead)
			if err != nil {
				return nil, err
			}
			reader, err := d.Receipts.Pipeline.Read(ctx, t.BudgetID)
			if err != nil {
				return nil, err
			}
			pages, err := d.Receipts.Pages.Pages(ctx, files)
			if err != nil {
				return nil, err
			}
			read, err = reader.ReadReceipt(llmusage.WithPurpose(ctx, model.LLMPurposeReceiptRead), pages)
			return read, err
		}); err != nil {
			return err
		}
	}
	if len(read.Items) == 0 {
		return tellReceipt(t, read)
	}
	sortCtx, err := with(ctx, pipeline.StepReceiptCategorize)
	if err == nil {
		var sorter ports.ReceiptSorter
		if sorter, err = d.Receipts.Pipeline.Sort(sortCtx, t.BudgetID); err == nil {
			shown := &shownSorter{ReceiptSorter: sorter, d: d, t: t}
			deps := ReceiptDeps{Categories: d.Receipts.Categories, Memory: shownMemory{d: d, t: t}}
			read, err = sortReceipt(sortCtx, deps, t.BudgetID, shown, read)
			if err != nil && shown.told {
				return err
			}
		}
	}
	if err != nil {
		t.Tell(TryStep{Step: string(pipeline.StepReceiptCategorize), State: TryFailed, Error: cmp.Or(tryProblem(err), "This step failed before any model was asked.")})
		return err
	}
	return tellReceipt(t, read)
}

func tellReceipt(t Try, r model.Receipt) error {
	t.Tell(TryStep{Step: tryStepEnd, State: TryDone, Output: TryReceiptEnd{Receipt: r, Split: receipt.SuggestUnpaid(r)}})
	return nil
}

// shownSorter tells of the first sorting.
type shownSorter struct {
	ports.ReceiptSorter
	d    TryDeps
	t    Try
	told bool
}

func (s *shownSorter) SortReceipt(
	ctx context.Context, r model.Receipt, categories []model.CategorySimplified, known []string,
) (out model.Receipt, err error) {
	s.told = true
	err = s.d.step(ctx, s.t, string(pipeline.StepReceiptCategorize), func(ctx context.Context) (any, error) {
		var err error
		out, err = s.ReceiptSorter.SortReceipt(ctx, r, categories, known)
		return out, err
	})
	return out, err
}

// shownMemory is memory.Receipts, telling what it recalled for each item and
// what the sorter made of it.
type shownMemory struct {
	d TryDeps
	t Try
}

func (s shownMemory) Known(ctx context.Context, budgetID uuid.UUID) ([]string, error) {
	return s.d.Memory.Things(ctx, budgetID)
}

func (shownMemory) Remember(context.Context, uuid.UUID, uuid.UUID) error {
	return errs.New(errs.CodeInternalError, "trying something out remembers nothing")
}

func (s shownMemory) File(
	ctx context.Context, budgetID uuid.UUID, r model.Receipt, categories []model.CategorySimplified,
	again func(context.Context, []model.ReceiptItem, []ports.PastAnswer) ([]ports.ReceiptPick, error),
) (model.Receipt, error) {
	// One vector for each item, though it is searched with twice.
	vectors := &rememberedVectors{Embedder: s.d.Memory.Embedder, made: map[string]*model.MemoryVector{}}
	err := s.d.step(ctx, s.t, tryStepRemember, func(ctx context.Context) (any, error) {
		items := []TryItem{}
		for _, it := range r.Items {
			if it.What == "" {
				continue
			}
			v, err := vectors.Embed(ctx, budgetID, it.What)
			if err != nil {
				logger.Logger(ctx).Warn("no embedding, going by words", "error", err)
			}
			alike, err := s.d.Memory.Store.Alike(ctx, model.MemorySearch{BudgetID: budgetID, Text: it.What, Vector: v, Limit: tryAlike})
			if err != nil {
				return nil, err
			}
			items = append(items, TryItem{Item: it.What, Vector: shownVector(it.What, v), Alike: emptyNotNull(alike)})
		}
		return items, nil
	})
	if err != nil {
		return r, err
	}
	service := s.d.Memory.Service
	service.Embedder = vectors
	return memory.Receipts{Memory: service}.File(ctx, budgetID, r, categories,
		func(ctx context.Context, items []model.ReceiptItem, past []ports.PastAnswer) (picks []ports.ReceiptPick, err error) {
			err = s.d.step(ctx, s.t, tryStepAgain, func(ctx context.Context) (any, error) {
				var err error
				if picks, err = again(ctx, items, past); err != nil {
					return nil, err
				}
				shown := make([]TryPick, len(items))
				for i, p := range picks {
					shown[i] = TryPick{Item: items[i].What, CategoryID: p.CategoryID}
					if p.Like != nil {
						shown[i].Like, shown[i].Disputed = p.Like.Thing, p.Like.Disputed
					}
				}
				return shown, nil
			})
			return picks, err
		})
}

type rememberedVectors struct {
	memory.Embedder
	made map[string]*model.MemoryVector
	err  error
}

func (r *rememberedVectors) Embed(ctx context.Context, budgetID uuid.UUID, text string) (*model.MemoryVector, error) {
	if v, ok := r.made[text]; ok || r.err != nil {
		return v, r.err // a server that is off would keep every item waiting
	}
	v, err := r.Embedder.Embed(ctx, budgetID, text)
	if err != nil {
		r.err = err
		return nil, err
	}
	r.made[text] = v
	return v, nil
}
