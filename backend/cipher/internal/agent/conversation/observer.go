package conversation

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	agentPrompts "github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/context"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/llm"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/llmusage"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/privacy"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

const observerMaxTokens = 4096

func usedPurchases(messages []sharedModel.AgentMessage) bool {
	return slices.ContainsFunc(messages, func(m sharedModel.AgentMessage) bool {
		return slices.ContainsFunc(m.ToolCalls, func(c sharedModel.ToolCall) bool { return c.Name == privacy.PurchasesTool })
	})
}

// Observer notes what a finished run added to its conversation, for
// ContextBuilder to put in place of the messages it covers.
type Observer struct {
	repo         repository.AgentMemoryRepository
	llmResolver  llm.LLMResolver
	bufferTokens int
	// loc is the zone observation timestamps are rendered in. Same zone get_today
	// resolves in, so an observation and the answer that produced it agree on what
	// day it is.
	loc         *time.Location
	countTokens tokenCounter
}

func NewObserver(
	repo repository.AgentMemoryRepository,
	llmResolver llm.LLMResolver,
	loc *time.Location,
) *Observer {
	return &Observer{
		repo:         repo,
		llmResolver:  llmResolver,
		bufferTokens: 2200,
		loc:          loc,
		countTokens:  countTokens,
	}
}

type AgentRunData struct {
	BudgetID       uuid.UUID
	UserID         uuid.UUID
	ConversationID uuid.UUID
	// Provider and Model answered the run. Its memory is written by them too, so
	// a chat with a model on the owner's server never reaches another one.
	Provider string
	Model    string
	Messages []sharedModel.AgentMessage
}

// OnRunPersisted is called after the agent run is finished. It creates
// observation buffer chunks based on the thresholds.
func (o *Observer) OnRunPersisted(ctx context.Context, data AgentRunData) error {
	log := logger.Logger(ctx)

	// find the last observed sequence
	lastSequence, err := o.repo.GetLastObservedSequence(ctx, data.BudgetID, data.UserID, data.ConversationID)
	if err != nil {
		log.Error("failed to get last observed sequence", "error", err)
		return err
	}

	unobserved := after(data.Messages, lastSequence)
	tokenCount, err := o.countTokens(unobserved)
	if err != nil {
		log.Error("failed to count tokens", "error", err)
		return err
	}

	if tokenCount < o.bufferTokens {
		log.Info("skipping buffer observation generation: threshold not reached",
			"current", tokenCount, "threshold", o.bufferTokens)
		return nil
	}

	now := time.Now()
	transcript := formatMessagesForObserver(unobserved, now, o.loc)
	if transcript == "" {
		log.Info("skipping observation generation: no observable transcript content")
		return nil
	}

	client, model, err := o.llmResolver.Resolve(ctx, data.Provider, data.Model)
	if err != nil {
		log.Error("error while resolving llm for memory persistence", "error", err)
		return nil
	}

	if usedPurchases(data.Messages) && !client.Privacy(llmusage.WithPurpose(ctx, sharedModel.LLMPurposeMemoryObserve)).Purchases() {
		log.Info("skipping observation generation: the chat has what was read off receipts")
		return nil
	}

	chatReq := sharedModel.ChatRequest{
		Provider:    data.Provider,
		Model:       model,
		Messages:    llm.Prompt(agentPrompts.ObservationalMemoryPrompt, transcript),
		ToolChoice:  []sharedModel.ToolChoice{{Type: sharedModel.ToolChoiceNone}},
		MaxTokens:   observerMaxTokens,
		Temperature: 0.2,
		ChatType:    sharedModel.MemoryChatType,
	}
	llm.SkipThinking(&chatReq)
	conversationID := data.ConversationID.String()
	res, err := client.Chat(llmusage.WithPurpose(ctx, sharedModel.LLMPurposeMemoryObserve), chatReq, &conversationID)
	if err != nil {
		log.Error("error on observation chat request", "status", errs.StatusOf(err))
		return nil
	}
	if res == nil {
		log.Error("no res returned from the observation llm")
		return nil
	}
	if len(res.Message.Content) == 0 {
		log.Error("no message content returned but the observation llm", "stopReason", res.StopReason)
		return nil
	}

	log.Info("observation received", "stopReason", res.StopReason, "outputTokens", res.Usage.OutputTokens,
		"outputBytes", len(res.Message.Content[0].Text))

	var observation sharedModel.AgentObservationalMemory

	observerJSON := utils.StripMarkdownFence(res.Message.Content[0].Text)
	if err := json.Unmarshal([]byte(observerJSON), &observation); err != nil {
		log.Error("failed to unmarshal llm observation res",
			"stopReason", res.StopReason, "outputTokens", res.Usage.OutputTokens, "outputBytes", len(observerJSON))
		return nil
	}

	if len(observation.Observations) == 0 {
		log.Error("llm generated no observations, skipping")
		return nil
	}

	earliest, latest := observedTimeBounds(unobserved, now, o.loc)
	if repaired := repairObservationTimes(observation.Observations, earliest, latest, o.loc); repaired > 0 {
		log.Warn(
			"repaired observation timestamps outside the observed window",
			"repaired", repaired,
			"total", len(observation.Observations),
			"earliest", earliest.Format(time.RFC3339),
			"latest", latest.Format(time.RFC3339),
		)
	}

	_, err = o.repo.CreateObservationalMemory(ctx, sharedModel.AgentObservationalMemory{
		BudgetID:          data.BudgetID,
		UserID:            data.UserID,
		ConversationID:    data.ConversationID,
		SequenceStart:     unobserved[0].Sequence,
		SequenceEnd:       unobserved[len(unobserved)-1].Sequence,
		Observations:      observation.Observations,
		CurrentTask:       observation.CurrentTask,
		SuggestedResponse: observation.SuggestedResponse,
	})
	if err != nil {
		log.Error("error while creating observation", "error", err)
		return err
	}

	return nil
}

// observedTimeBounds is the real time span of the messages handed to the
// observer, used to bound the timestamps it returns.
func observedTimeBounds(
	messages []sharedModel.AgentMessage,
	now time.Time,
	loc *time.Location,
) (earliest, latest time.Time) {
	for _, msg := range messages {
		at := messageTime(msg, now, loc)
		if earliest.IsZero() || at.Before(earliest) {
			earliest = at
		}
		if latest.IsZero() || at.After(latest) {
			latest = at
		}
	}
	return earliest, latest
}

// repairObservationTimes replaces any timestamp the observer did not take from
// the transcript.
//
// date and time are generated by the LLM, and before the transcript carried
// real timestamps it had nothing to derive them from — every observation came
// back with the same invented clock time. Instructing the model to copy them is
// necessary but not sufficient: a timestamp that does not parse, or that falls
// outside the span of the messages actually being observed, is provably not
// from the transcript, so it is clamped to that span instead of being stored.
func repairObservationTimes(
	observations []sharedModel.AgentObservations,
	earliest, latest time.Time,
	loc *time.Location,
) int {
	if earliest.IsZero() || latest.IsZero() {
		return 0
	}

	repaired := 0
	for i := range observations {
		stamp := strings.TrimSpace(observations[i].Date + " " + observations[i].Time)
		parsed, err := time.ParseInLocation(observerDateLayout+" "+observerTimeLayout, stamp, loc)

		switch {
		case err != nil:
			// Unparseable: attribute it to the end of the observed span, which is
			// the most recent thing it could plausibly describe.
			parsed = latest
		case parsed.Before(earliest.Truncate(time.Minute)):
			parsed = earliest
		case parsed.After(latest):
			parsed = latest
		default:
			continue
		}

		observations[i].Date = parsed.Format(observerDateLayout)
		observations[i].Time = parsed.Format(observerTimeLayout)
		repaired++
	}
	return repaired
}
