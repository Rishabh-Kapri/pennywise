package memory

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	agentPrompts "github.com/Rishabh-Kapri/pennywise/backend/cipher/agent/context"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/agent/llm"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/agent/tools"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/llmusage"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/privacy"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"

	"github.com/google/uuid"
	"github.com/pkoukk/tiktoken-go"
)

const (
	defaultTokenEncoding = "cl100k_base"
	tiktokenMultiplier   = 1.4
	observerMaxTokens    = 4096
)

type MemoryContextRequest struct {
	BudgetID       uuid.UUID
	ConversationID uuid.UUID
	UserID         uuid.UUID
	CurrentModel   string
	Messages       []sharedModel.AgentMessage
	PrevMessages   []sharedModel.ConversationMessage
	PrevRuns       []sharedModel.AgentRun
}

type MemoryContext struct {
	Messages           []sharedModel.AgentMessage
	ActiveObservations []sharedModel.AgentObservationalMemory
}

type tokenCountMessage struct {
	Sequence   int                        `json:"-"`
	Role       sharedModel.Role           `json:"role"`
	Content    []sharedModel.ContentBlock `json:"content,omitempty"`
	ToolCalls  []sharedModel.ToolCall     `json:"toolCalls,omitempty"`
	ToolResult *sharedModel.ToolResult    `json:"toolResult,omitempty"`
}

type AgentRunData struct {
	BudgetID       uuid.UUID
	UserID         uuid.UUID
	ConversationID uuid.UUID
	Messages       []sharedModel.AgentMessage
}

type Memory interface {
	GetWorkingMemory(ctx context.Context, budgetID, userID uuid.UUID) string
	PrepareContext(ctx context.Context, req MemoryContextRequest) (*MemoryContext, error)
	OnRunPersisted(ctx context.Context, data AgentRunData) error
}

type memory struct {
	agentMemoryRepo  repository.AgentMemoryRepository
	llmResolver      llm.LLMResolver
	bufferTokens     int
	messageTokens    int
	bufferActivation float32
	// loc is the zone observation timestamps are rendered in. Same zone get_today
	// resolves in, so an observation and the answer that produced it agree on what
	// day it is.
	loc *time.Location
	// countTokensFn is injectable so budget enforcement can be tested without
	// tiktoken, which fetches its encoding file over the network on first use.
	countTokensFn func([]sharedModel.AgentMessage, int) (int, error)
}

func (m *memory) location() *time.Location {
	if m.loc == nil {
		return time.Local
	}
	return m.loc
}

func (m *memory) countTokens(messages []sharedModel.AgentMessage, lastSequence int) (int, error) {
	if m.countTokensFn != nil {
		return m.countTokensFn(messages, lastSequence)
	}
	return countTokens(messages, lastSequence)
}

// memory service should be singleton
func NewMemoryService(
	agentMemoryRepo repository.AgentMemoryRepository,
	llmResolver llm.LLMResolver,
	loc *time.Location,
) Memory {
	if loc == nil {
		loc = time.Local
	}
	service := &memory{
		agentMemoryRepo:  agentMemoryRepo,
		llmResolver:      llmResolver,
		bufferTokens:     2200,
		messageTokens:    8000,
		bufferActivation: 0.8,
		loc:              loc,
	}
	return service
}

// returns messages in text format with system role messages removed
func formatMessagesForTokenCount(messages []sharedModel.AgentMessage, lastSequence *int) string {
	var tokenMessage []tokenCountMessage
	if lastSequence == nil || *lastSequence <= 0 {
		tokenMessage = make([]tokenCountMessage, 0, len(messages))
	} else {
		tokenMessage = make([]tokenCountMessage, 0, *lastSequence+1)
	}

	for _, msg := range messages {
		if lastSequence != nil && msg.Sequence <= *lastSequence {
			continue
		}
		if msg.Role == sharedModel.RoleSystem {
			continue
		}
		tokenMessage = append(tokenMessage, tokenCountMessage{
			Sequence:   msg.Sequence,
			Role:       msg.Role,
			Content:    msg.Content,
			ToolCalls:  msg.ToolCalls,
			ToolResult: msg.ToolResult,
		})
	}

	payload, err := json.Marshal(tokenMessage)
	if err != nil {
		logger.Logger(context.Background()).Error("error while marshalling", "error", err)
		return ""
	}

	return string(payload)
}

// observerTimeLayout is the timestamp rendered next to each transcript entry and
// the format the observer is told to copy back.
const (
	observerDateLayout = "2006-01-02"
	observerTimeLayout = "15:04"
)

// messageTime is when a message happened, in the agent's timezone. Replayed
// messages carry their stored CreatedAt; messages produced during the current
// run have none, and "now" is correct for those since the observer runs
// immediately after the run completes.
func messageTime(msg sharedModel.AgentMessage, now time.Time, loc *time.Location) time.Time {
	if msg.CreatedAt.IsZero() {
		return now.In(loc)
	}
	return msg.CreatedAt.In(loc)
}

func formatMessagesForObserver(
	messages []sharedModel.AgentMessage,
	lastSequence *int,
	now time.Time,
	loc *time.Location,
) string {
	var b strings.Builder
	hasContent := false

	b.WriteString("## New Message History To Observe\n\n")
	b.WriteString("System/developer messages are intentionally omitted. ")
	b.WriteString("Tool call arguments and internal IDs are intentionally omitted. ")
	b.WriteString("Tool results are included only as evidence for conversation continuity.\n\n")
	b.WriteString(fmt.Sprintf(
		"Each entry is prefixed with the real timestamp it occurred at, in %s. "+
			"Copy those into the date and time fields; do not infer them.\n\n",
		loc.String(),
	))

	for _, msg := range messages {
		if lastSequence != nil && msg.Sequence <= *lastSequence {
			continue
		}
		if msg.Role == sharedModel.RoleSystem {
			continue
		}

		at := messageTime(msg, now, loc)

		before := b.Len()
		if msg.ToolResult != nil {
			appendToolResultForObserver(&b, msg.ToolResult, msg.Sequence, at)
		} else if text := contentBlocksText(msg.Content); text != "" {
			appendObserverSection(&b, roleLabel(msg.Role), text, msg.Sequence, at)
		}
		if b.Len() > before {
			hasContent = true
		}
	}

	if !hasContent {
		return ""
	}

	return strings.TrimSpace(b.String())
}

func appendToolResultForObserver(
	b *strings.Builder,
	result *sharedModel.ToolResult,
	sequence int,
	at time.Time,
) {
	if result == nil || result.Name == tools.GetSchemaToolName {
		return
	}

	text := contentBlocksText(result.Content)
	if text == "" {
		return
	}

	title := "Tool Result"
	switch result.Name {
	case tools.UpdateWorkingMemoryToolName:
		title = "Working Memory Update Result"
	case tools.GetBudgetInfoToolName, tools.ExecuteSQLToolName:
		title = "Finance Lookup Result"
	}
	if result.IsError {
		title += " Error"
	}

	appendObserverSection(b, title, text, sequence, at)
}

func appendObserverSection(b *strings.Builder, title string, text string, sequence int, at time.Time) {
	b.WriteString(fmt.Sprintf("%d. [%s %s] ",
		sequence, at.Format(observerDateLayout), at.Format(observerTimeLayout)))
	b.WriteString(title)
	b.WriteString(":\n")
	b.WriteString(text)
	b.WriteString("\n\n")
}

func roleLabel(role sharedModel.Role) string {
	switch role {
	case sharedModel.RoleUser:
		return "User"
	case sharedModel.RoleAssistant:
		return "Assistant"
	case sharedModel.RoleTool:
		return "Tool Result"
	default:
		return fmt.Sprintf("%s", role)
	}
}

func contentBlocksText(blocks []sharedModel.ContentBlock) string {
	parts := make([]string, 0, len(blocks))
	for _, block := range blocks {
		if block.Type == "text" && block.Text != "" {
			parts = append(parts, block.Text)
		}
	}
	return strings.Join(parts, "\n\n")
}

func countTokens(messages []sharedModel.AgentMessage, lastSequence int) (int, error) {
	tkm, err := tiktoken.GetEncoding(defaultTokenEncoding)
	if err != nil {
		return 0, errs.Wrap(errs.CodeInternalError, "failed to get token encoding", err)
	}

	text := formatMessagesForTokenCount(messages, &lastSequence)

	tokens := tkm.Encode(text, nil, nil)
	tokenCount := tiktokenMultiplier * float32(len(tokens)) // tiktoken undercounts

	return int(tokenCount), nil
}

func observedSequence(messages []sharedModel.AgentMessage, lastSequence int) (seqStart, seqEnd int) {
	for _, msg := range messages {
		if msg.Role != sharedModel.RoleSystem && msg.Sequence > lastSequence {
			seqStart = msg.Sequence
			break
		}
	}

	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role != sharedModel.RoleSystem && messages[i].Sequence > lastSequence {
			seqEnd = messages[i].Sequence
			break
		}
	}

	return seqStart, seqEnd
}

func observationsToMessages(b *strings.Builder, observations []sharedModel.AgentObservations) {
	priorityToText := map[sharedModel.ObservationPriority]string{
		sharedModel.ObservationPriorityHigh:      "🔴",
		sharedModel.ObservationPriorityMedium:    "🟡",
		sharedModel.ObservationPriorityLow:       "🟢",
		sharedModel.ObservationPriorityCompleted: "✅",
	}
	for _, obs := range observations {
		b.WriteString(fmt.Sprintf("-%s %s:%s %s\n", priorityToText[obs.Priority], obs.Date, obs.Time, obs.Text))
		if obs.SupportingDetails != nil {
			b.WriteString(fmt.Sprintf("%s\n\n", strings.Join(obs.SupportingDetails, "\n")))
		}
	}
}

func (m *memory) GetWorkingMemory(ctx context.Context, budgetID, userID uuid.UUID) string {
	workingMemory, err := m.agentMemoryRepo.GetWorkingMemory(ctx, budgetID, userID)
	if err != nil {
		return ""
	}

	return string(workingMemory.Document)
}

func (m *memory) PrepareContext(ctx context.Context, req MemoryContextRequest) (*MemoryContext, error) {
	log := logger.Logger(ctx)

	// tiktoken downloads its encoding on first use, so counting can fail for
	// reasons unrelated to this conversation. Fail open: passing the messages
	// through unchanged is far better than failing the user's chat outright.
	tokenCount, err := m.countTokens(req.Messages, 0)
	if err != nil {
		log.Error("failed to count tokens, skipping compaction", "error", err)
		return &MemoryContext{req.Messages, nil}, nil
	}
	log.Info(
		"tokens",
		"count",
		tokenCount,
		"budgetId",
		req.BudgetID,
		"userId",
		req.UserID,
		"conversationId",
		req.ConversationID,
	)

	if tokenCount < m.messageTokens {
		log.Info("skipping observation context addition: threshold not reached", "threshold", m.messageTokens)
		return &MemoryContext{req.Messages, nil}, nil
	}

	rawTailTokens := int((float32(m.messageTokens) * (1 - m.bufferActivation)))

	observations, err := m.agentMemoryRepo.GetObservationalMemory(
		ctx,
		req.BudgetID,
		req.UserID,
		req.ConversationID,
	)
	if err != nil {
		return nil, err
	}

	messages := slices.Clone(req.Messages)
	activeObservations := []sharedModel.AgentObservationalMemory{}

	var b strings.Builder

	for _, om := range observations {
		startIdx := slices.IndexFunc(messages, func(m sharedModel.AgentMessage) bool {
			return m.Sequence == om.SequenceStart
		})

		// need special handling for end index, since we can have
		// 14 assistant tool call
		// 14 tool result
		// 14 assistant final answer
		// we want the last final answer index
		endIdx := -1
		for i := len(messages) - 1; i >= 0; i-- {
			if messages[i].Sequence == om.SequenceEnd {
				endIdx = i
				break
			}
		}

		if startIdx != -1 && endIdx != -1 && startIdx <= endIdx {
			// replace the sequence start and end with the observations
			observationsToMessages(&b, om.Observations)
			messages[startIdx] = sharedModel.AgentMessage{
				Role:     sharedModel.RoleSystem,
				Sequence: om.SequenceStart,
				Content:  []sharedModel.ContentBlock{{Type: "text", Text: b.String()}},
			}
			messages = slices.Delete(messages, startIdx+1, endIdx+1)
			b.Reset()
			activeObservations = append(activeObservations, om)
		}

		remainingTokens, _ := m.countTokens(messages, 0)

		if remainingTokens <= rawTailTokens {
			// we want to keep the raw messages intact from here on
			break
		}
	}
	// Observation substitution is best-effort: it does nothing when no
	// observations have been written yet, or when stored sequence spans no longer
	// line up with the current message list. Without the enforcement below the
	// oversized list was returned anyway and the provider rejected the request,
	// which made the budget advisory rather than real.
	messages = m.enforceTokenBudget(ctx, messages)

	tokenCount, err = m.countTokens(messages, 0)
	if err != nil {
		log.Warn("failed to count tokens after compaction", "error", err)
	}
	log.Info("prepared context", "tokenCount", tokenCount, "observations", len(activeObservations))

	return &MemoryContext{messages, activeObservations}, nil
}

// toolResultPlaceholder replaces the body of an old tool result. Tool output is
// the dominant source of growth — one execute_sql call can park hundreds of rows
// of JSON in context for the rest of the conversation — so shrinking it reclaims
// far more than dropping conversational turns, and costs the model much less.
const toolResultPlaceholder = "[earlier tool result omitted to stay within the context budget]"

// recentSequencesKept is how many trailing conversation turns keep their full
// tool output. Counted in turns rather than messages because a single turn can
// span many messages (assistant call, several results, final answer), which
// would otherwise put a genuinely old result inside the "recent" window. The
// current turn and the one before it are what the model is still reasoning
// about; anything older is reference material at best.
const recentSequencesKept = 2

// enforceTokenBudget brings messages under m.messageTokens, in two passes.
//
// The message list must stay structurally valid throughout: an assistant
// tool_use block with no matching tool_result is rejected by the provider, so
// pass one keeps every message and only shrinks old tool-result bodies, and pass
// two drops assistant/tool pairs together rather than individually.
func (m *memory) enforceTokenBudget(
	ctx context.Context,
	messages []sharedModel.AgentMessage,
) []sharedModel.AgentMessage {
	log := logger.Logger(ctx)

	withinBudget := func(msgs []sharedModel.AgentMessage) bool {
		count, err := m.countTokens(msgs, 0)
		if err != nil {
			// Fail open: a counting error should not truncate a valid conversation.
			log.Warn("failed to count tokens while enforcing budget", "error", err)
			return true
		}
		return count <= m.messageTokens
	}

	if withinBudget(messages) {
		return messages
	}

	// Pass one: blank out old tool-result bodies, keeping the envelope intact.
	maxSequence := 0
	for _, msg := range messages {
		if msg.Sequence > maxSequence {
			maxSequence = msg.Sequence
		}
	}
	shrinkBeforeSequence := maxSequence - recentSequencesKept

	shrunk := 0
	for i := range messages {
		if messages[i].Sequence > shrinkBeforeSequence {
			continue
		}
		result := messages[i].ToolResult
		if result == nil || len(result.Content) == 0 {
			continue
		}
		if len(result.Content) == 1 && result.Content[0].Text == toolResultPlaceholder {
			continue
		}

		trimmed := *result
		trimmed.Content = []sharedModel.ContentBlock{{Type: "text", Text: toolResultPlaceholder}}
		messages[i].ToolResult = &trimmed
		shrunk++
	}
	if shrunk > 0 {
		log.Warn("context budget exceeded: shrank old tool results", "count", shrunk)
		if withinBudget(messages) {
			return messages
		}
	}

	// Pass two: drop from the oldest, in whole tool-call groups. A group is an
	// assistant message carrying tool calls plus the tool results answering it.
	dropped := 0
	for !withinBudget(messages) {
		start := firstDroppableIndex(messages)
		if start < 0 {
			log.Warn("context budget still exceeded but nothing further can be dropped safely")
			break
		}

		end := start + 1
		if len(messages[start].ToolCalls) > 0 {
			for end < len(messages) && messages[end].Role == sharedModel.RoleTool {
				end++
			}
		}
		// Never strand the final user message.
		if end >= len(messages) {
			break
		}

		messages = slices.Delete(messages, start, end)
		dropped += end - start
	}

	if dropped > 0 {
		log.Warn("context budget exceeded: dropped oldest messages", "count", dropped)
		messages = slices.Insert(messages, firstNonSystemIndex(messages), sharedModel.AgentMessage{
			Role: sharedModel.RoleSystem,
			Content: []sharedModel.ContentBlock{{
				Type: "text",
				Text: "[earlier turns in this conversation were omitted to stay within the context budget]",
			}},
		})
	}

	return messages
}

// firstDroppableIndex returns the oldest message that may be removed: never a
// system message, and never the trailing user turn the run is answering.
func firstDroppableIndex(messages []sharedModel.AgentMessage) int {
	for i, msg := range messages {
		if msg.Role == sharedModel.RoleSystem {
			continue
		}
		if i == len(messages)-1 {
			return -1
		}
		// A tool result cannot lead: its assistant message was already dropped, so
		// removing it here is safe, but it should never be the group anchor.
		return i
	}
	return -1
}

func firstNonSystemIndex(messages []sharedModel.AgentMessage) int {
	for i, msg := range messages {
		if msg.Role != sharedModel.RoleSystem {
			return i
		}
	}
	return len(messages)
}

// This is called after the agent run is finished
// observedTimeBounds is the real time span of the messages handed to the
// observer, used to bound the timestamps it returns.
func observedTimeBounds(
	messages []sharedModel.AgentMessage,
	lastSequence int,
	now time.Time,
	loc *time.Location,
) (earliest, latest time.Time) {
	for _, msg := range messages {
		if msg.Sequence <= lastSequence || msg.Role == sharedModel.RoleSystem {
			continue
		}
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

func usedPurchases(messages []sharedModel.AgentMessage) bool {
	return slices.ContainsFunc(messages, func(m sharedModel.AgentMessage) bool {
		return slices.ContainsFunc(m.ToolCalls, func(c sharedModel.ToolCall) bool { return c.Name == privacy.PurchasesTool })
	})
}

// Create observation buffer chunks based on the thresholds
func (m *memory) OnRunPersisted(ctx context.Context, data AgentRunData) error {
	log := logger.Logger(ctx)

	// find the last observed sequence
	lastSequence, err := m.agentMemoryRepo.GetLastObservedSequence(
		ctx,
		data.BudgetID,
		data.UserID,
		data.ConversationID,
	)
	if err != nil {
		log.Error("failed to get last observed sequence", "error", err)
		return err
	}

	tokenCount, err := countTokens(data.Messages, lastSequence)
	if err != nil {
		log.Error("failed to count tokens", "error", err)
		return err
	}

	if tokenCount < m.bufferTokens {
		log.Info(
			"skipping buffer observation generation: threshold not reached",
			"current",
			tokenCount,
			"threshold",
			m.bufferTokens,
		)
		return nil
	}

	// get transcript to
	now := time.Now()
	transcript := formatMessagesForObserver(data.Messages, &lastSequence, now, m.location())
	if transcript == "" {
		log.Info("skipping observation generation: no observable transcript content")
		return nil
	}

	// generate observation
	systemPrompt := sharedModel.AgentMessage{
		Role: sharedModel.RoleSystem,
		Content: []sharedModel.ContentBlock{
			{Type: "text", Text: agentPrompts.ObservationalMemoryPrompt},
		},
	}
	historyMessage := sharedModel.AgentMessage{
		Role: sharedModel.RoleUser,
		Content: []sharedModel.ContentBlock{
			{Type: "text", Text: transcript},
		},
	}

	client, model, err := m.llmResolver.Resolve(ctx, "openrouter", "google/gemini-2.5-flash")
	if err != nil {
		log.Error("error while resolving llm for memory persistence", "error", err)
		return nil
	}

	// Penny's answers repeat what it found, so the whole chat stays away from a
	// model that isn't allowed to see receipts.
	if usedPurchases(data.Messages) && !client.Privacy(llmusage.WithPurpose(ctx, sharedModel.LLMPurposeMemoryObserve)).Purchases() {
		log.Info("skipping observation generation: the chat has what was read off receipts")
		return nil
	}

	chatReq := sharedModel.ChatRequest{
		Provider:    "openrouter",
		Model:       model,
		Messages:    []sharedModel.AgentMessage{systemPrompt, historyMessage},
		Tools:       nil,
		ToolChoice:  []sharedModel.ToolChoice{{Type: sharedModel.ToolChoiceNone}},
		MaxTokens:   observerMaxTokens,
		Temperature: 0.2,
		ChatType:    sharedModel.MemoryChatType,
	}
	conversationID := data.ConversationID.String()
	res, err := client.Chat(llmusage.WithPurpose(ctx, sharedModel.LLMPurposeMemoryObserve), chatReq, &conversationID)
	if err != nil {
		log.Error("error on observation chat request", "error", err)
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

	log.Info("observation", "res", res)

	msg := res.Message.Content[0]
	var observation sharedModel.AgentObservationalMemory

	observerJSON := utils.StripMarkdownFence(msg.Text)
	if err := json.Unmarshal([]byte(observerJSON), &observation); err != nil {
		log.Error(
			"failed to unmarshal llm observation res",
			"error",
			err,
			"stopReason",
			res.StopReason,
			"outputTokens",
			res.Usage.OutputTokens,
			"outputChars",
			len(observerJSON),
		)
		return nil
	}

	if len(observation.Observations) == 0 {
		log.Error("llm generated no observations, skipping")
		return nil
	}

	earliest, latest := observedTimeBounds(data.Messages, lastSequence, now, m.location())
	if repaired := repairObservationTimes(
		observation.Observations, earliest, latest, m.location(),
	); repaired > 0 {
		log.Warn(
			"repaired observation timestamps outside the observed window",
			"repaired", repaired,
			"total", len(observation.Observations),
			"earliest", earliest.Format(time.RFC3339),
			"latest", latest.Format(time.RFC3339),
		)
	}

	sequenceStart, sequenceEnd := observedSequence(data.Messages, lastSequence)
	if sequenceStart == 0 || sequenceEnd == 0 {
		log.Warn("wrong sequences received", "sequenceStart", sequenceStart, "sequenceEnd", sequenceEnd)
		return nil
	}

	_, err = m.agentMemoryRepo.CreateObservationalMemory(ctx, sharedModel.AgentObservationalMemory{
		BudgetID:          data.BudgetID,
		UserID:            data.UserID,
		ConversationID:    data.ConversationID,
		SequenceStart:     sequenceStart,
		SequenceEnd:       sequenceEnd,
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
