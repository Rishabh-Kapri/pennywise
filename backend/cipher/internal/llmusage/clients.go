package llmusage

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"math"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/decisions"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/llm"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/client"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"

	"github.com/google/uuid"
)

// errorLimit bounds the provider error kept on a row.
const errorLimit = 500

// Key is the saved model a client runs: which provider's key, who owns it,
// and the model's row, whose price the store applies when the provider
// reports no cost.
type Key struct {
	Provider sharedModel.LLMProviderName
	OwnerID  uuid.UUID
	ModelID  uuid.UUID
}

// call is one model call being timed; finish turns it into a row.
type call struct {
	ctx     context.Context
	key     Key
	purpose sharedModel.LLMUsagePurpose
	model   string
	request *sharedModel.LLMRequest
	started time.Time
}

func (k Key) start(ctx context.Context, purpose sharedModel.LLMUsagePurpose, model string) call {
	return call{ctx: ctx, key: k, purpose: purpose, model: model, started: time.Now()}
}

// finish builds the row. model is what the provider said answered ("" keeps
// the requested one); usage may be nil when the call returned none.
func (c call) finish(model string, usage *sharedModel.Usage, stopReason sharedModel.StopReason, err error) sharedModel.LLMUsage {
	row := sharedModel.LLMUsage{
		Purpose:   c.purpose,
		Provider:  string(c.key.Provider),
		Model:     cmp.Or(model, c.model),
		LatencyMs: int(time.Since(c.started).Milliseconds()),
		Status:    sharedModel.LLMUsageStatusOK,
		Request:   c.request,
	}
	if c.key.OwnerID != uuid.Nil {
		row.UserID = new(c.key.OwnerID)
	}
	if c.key.ModelID != uuid.Nil {
		row.ModelID = new(c.key.ModelID)
	}
	if budgetID, berr := utils.BudgetIDFromContext(c.ctx); berr == nil && budgetID != uuid.Nil {
		row.BudgetID = &budgetID
	}
	if runID, ok := AgentRunFrom(c.ctx); ok {
		row.AgentRunID = &runID
	}
	if version := PromptVersionFrom(c.ctx); version != "" {
		row.PromptVersion = &version
	}
	if stopReason != "" {
		row.StopReason = new(string(stopReason))
	}
	if err != nil {
		row.Status = sharedModel.LLMUsageStatusError
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || c.ctx.Err() != nil {
			row.Status = sharedModel.LLMUsageStatusCancelled
		}
		msg := []rune(err.Error())
		row.Error = new(string(msg[:min(len(msg), errorLimit)]))
	}
	if usage != nil {
		applyUsage(&row, *usage)
	}
	// A local model costs nothing per call.
	if c.key.Provider == sharedModel.LLMProviderOllama && row.CostMicros == nil {
		row.CostMicros = new(int64(0))
	}
	return row
}

// applyUsage copies the counts a provider reported. A provider that reported
// nothing leaves them NULL rather than claiming zero.
func applyUsage(row *sharedModel.LLMUsage, u sharedModel.Usage) {
	if u.Available || u.InputTokens > 0 || u.OutputTokens > 0 || u.CacheReadTokens > 0 || u.CacheWriteTokens > 0 {
		row.InputTokens = &u.InputTokens
		row.OutputTokens = &u.OutputTokens
		row.CacheReadTokens = &u.CacheReadTokens
		row.CacheWriteTokens = &u.CacheWriteTokens
	}
	if u.Cost != nil && *u.Cost >= 0 && !math.IsNaN(*u.Cost) && !math.IsInf(*u.Cost, 0) {
		row.CostMicros = new(int64(math.Round(*u.Cost * 1_000_000)))
	}
}

// LLM records every Chat and Stream call of a chat client.
type LLM struct {
	inner    llm.LLM
	key      Key
	recorder Recorder
}

// WrapLLM returns inner unchanged when there's no recorder.
func WrapLLM(inner llm.LLM, key Key, recorder Recorder) llm.LLM {
	if recorder == nil {
		return inner
	}
	return &LLM{inner: inner, key: key, recorder: recorder}
}

func (l *LLM) Chat(
	ctx context.Context,
	req sharedModel.ChatRequest,
	conversationID *string,
) (*sharedModel.ChatResponse, error) {
	c := l.key.start(ctx, PurposeFrom(ctx, sharedModel.LLMPurposeOther), req.Model)
	c.request = keptRequest(ctx, c.purpose, func() []sharedModel.LLMRequestPart { return chatParts(req) })
	res, err := l.inner.Chat(ctx, req, conversationID)
	row := c.finish("", nil, "", err)
	if res != nil {
		row = c.finish(res.Model, &res.Usage, res.StopReason, err)
	}
	l.recorder.Record(ctx, row)
	watch(ctx, row, l.key, func() []sharedModel.LLMRequestPart { return chatParts(req) }, replyText(res))
	return res, err
}

func (l *LLM) Stream(
	ctx context.Context,
	req sharedModel.ChatRequest,
	conversationID *string,
) <-chan sharedModel.StreamChunk {
	c := l.key.start(ctx, PurposeFrom(ctx, sharedModel.LLMPurposeOther), req.Model)
	upstream := l.inner.Stream(ctx, req, conversationID)
	out := make(chan sharedModel.StreamChunk)

	go func() {
		defer close(out)
		var (
			usage      *sharedModel.Usage
			model      string
			stopReason sharedModel.StopReason
			streamErr  error
			completed  bool
		)
		// Recorded before out closes, so the row exists by the time the caller
		// sees the stream end.
		defer func() {
			if streamErr == nil && !completed {
				streamErr = errors.New("llm stream closed without a completion event")
			}
			l.recorder.Record(ctx, c.finish(model, usage, stopReason, streamErr))
		}()

		for {
			select {
			case chunk, ok := <-upstream:
				if !ok {
					return
				}
				switch chunk.Type {
				case sharedModel.ChunkEventCompleted:
					completed = true
					u := chunk.Usage
					usage = &u
					model = chunk.Model
					stopReason = chunk.StopReason
				case sharedModel.ChunkEventError:
					streamErr = errors.New(chunk.Text)
				}
				select {
				case out <- chunk:
				case <-ctx.Done():
					streamErr = ctx.Err()
					go drain(upstream)
					return
				}
			case <-ctx.Done():
				streamErr = ctx.Err()
				go drain(upstream)
				return
			}
		}
	}()
	return out
}

// drain lets the provider's goroutine finish once nobody reads its stream.
func drain(ch <-chan sharedModel.StreamChunk) {
	for range ch {
	}
}

// Decisions records every Ask of a decisions client.
type Decisions struct {
	inner    decisions.Decisions
	key      Key
	recorder Recorder
}

// WrapDecisions returns inner unchanged when there's no recorder.
func WrapDecisions(inner decisions.Decisions, key Key, recorder Recorder) decisions.Decisions {
	if recorder == nil {
		return inner
	}
	return &Decisions{inner: inner, key: key, recorder: recorder}
}

func (d *Decisions) Ask(ctx context.Context, req sharedModel.DecisionRequest) (*sharedModel.DecisionResponse, error) {
	c := d.key.start(ctx, PurposeFrom(ctx, sharedModel.LLMPurposeDecision), req.Model)
	c.request = keptRequest(ctx, c.purpose, func() []sharedModel.LLMRequestPart { return decisionParts(req) })
	res, err := d.inner.Ask(ctx, req)
	row, reply := c.finish("", nil, "", err), ""
	if res != nil {
		row = c.finish(res.Model, &res.Usage, "", err)
		answers, _ := json.MarshalIndent(res.Answers, "", "  ")
		reply = string(answers)
	}
	d.recorder.Record(ctx, row)
	watch(ctx, row, d.key, func() []sharedModel.LLMRequestPart { return decisionParts(req) }, reply)
	return res, err
}

// Embedder records every Embed call. Embedding APIs here report no usage, so
// its rows carry latency and status only.
type Embedder struct {
	inner    client.Embedder
	key      Key
	recorder Recorder
}

// WrapEmbedder returns inner unchanged when there's no recorder.
func WrapEmbedder(inner client.Embedder, key Key, recorder Recorder) client.Embedder {
	if recorder == nil {
		return inner
	}
	return &Embedder{inner: inner, key: key, recorder: recorder}
}

func (e *Embedder) Embed(ctx context.Context, model string, text string) ([]float64, error) {
	// Always "embedding", even inside an agent run or a pipeline step: an
	// embedding is never one of the step's own model turns.
	c := e.key.start(ctx, sharedModel.LLMPurposeEmbedding, model)
	vector, err := e.inner.Embed(ctx, model, text)
	e.recorder.Record(ctx, c.finish("", nil, "", err))
	return vector, err
}
