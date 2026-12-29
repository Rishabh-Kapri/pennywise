package conversation

import (
	"context"
	"slices"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/llm"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

// toolResultPlaceholder replaces the body of an old tool result. Tool output is
// the dominant source of growth — one list_transactions call can park hundreds of rows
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

// enforceTokenBudget brings messages under b.messageTokens, in two passes.
//
// The message list must stay structurally valid throughout: an assistant
// tool_use block with no matching tool_result is rejected by the provider, so
// pass one keeps every message and only shrinks old tool-result bodies, and pass
// two drops assistant/tool pairs together rather than individually.
func (b *ContextBuilder) enforceTokenBudget(
	ctx context.Context,
	messages []sharedModel.AgentMessage,
) []sharedModel.AgentMessage {
	log := logger.Logger(ctx)

	withinBudget := func(msgs []sharedModel.AgentMessage) bool {
		count, err := b.countTokens(msgs)
		if err != nil {
			// Fail open: a counting error should not truncate a valid conversation.
			log.Warn("failed to count tokens while enforcing budget", "error", err)
			return true
		}
		return count <= b.messageTokens
	}

	if withinBudget(messages) {
		return messages
	}

	// Pass one: blank out old tool-result bodies, keeping the envelope intact.
	maxSequence := 0
	for _, msg := range messages {
		maxSequence = max(maxSequence, msg.Sequence)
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
		trimmed.Content = llm.TextBlocks(toolResultPlaceholder)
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
	// System messages stay, and so does the trailing user turn the run answers.
	dropped := 0
	for !withinBudget(messages) {
		start := firstNonSystemIndex(messages)
		if start >= len(messages)-1 {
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
		messages = slices.Insert(messages, firstNonSystemIndex(messages), llm.TextMessage(sharedModel.RoleSystem,
			"[earlier turns in this conversation were omitted to stay within the context budget]"))
	}

	return messages
}

func firstNonSystemIndex(messages []sharedModel.AgentMessage) int {
	for i, msg := range messages {
		if msg.Role != sharedModel.RoleSystem {
			return i
		}
	}
	return len(messages)
}
