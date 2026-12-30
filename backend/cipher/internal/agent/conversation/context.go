package conversation

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/llm"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

var emptyLists = regexp.MustCompile(`"[^"]*"\s*:\s*(\{\s*\}|\[\s*\]|""|null)`)

// ContextBuilder gives a run what is remembered: the working memory, and the
// conversation cut to what fits the model.
type ContextBuilder struct {
	repo             repository.AgentMemoryRepository
	messageTokens    int
	bufferActivation float32
	countTokens      tokenCounter
}

func NewContextBuilder(repo repository.AgentMemoryRepository) *ContextBuilder {
	return &ContextBuilder{repo: repo, messageTokens: 6000, bufferActivation: 0.8, countTokens: countTokens}
}

func (b *ContextBuilder) GetWorkingMemory(ctx context.Context, budgetID, userID uuid.UUID) string {
	workingMemory, err := b.repo.GetWorkingMemory(ctx, budgetID, userID)
	if err != nil {
		return ""
	}

	// An empty document has nothing in it but empty lists.
	document := string(workingMemory.Document)
	if !strings.ContainsFunc(emptyLists.ReplaceAllString(document, ""), unicode.IsLetter) {
		return ""
	}
	return document
}

type ContextRequest struct {
	BudgetID       uuid.UUID
	ConversationID uuid.UUID
	UserID         uuid.UUID
	Messages       []sharedModel.AgentMessage
}

// PrepareContext is the messages to send, with the oldest replaced by what was
// observed of them once the conversation is over the token budget.
func (b *ContextBuilder) PrepareContext(ctx context.Context, req ContextRequest) ([]sharedModel.AgentMessage, error) {
	log := logger.Logger(ctx)

	// Fail open: passing the messages through unchanged is far better than
	// failing the user's chat outright.
	tokenCount, err := b.countTokens(req.Messages)
	if err != nil {
		log.Error("failed to count tokens, skipping compaction", "error", err)
		return req.Messages, nil
	}
	log.Info("tokens", "count", tokenCount,
		"budgetId", req.BudgetID, "userId", req.UserID, "conversationId", req.ConversationID)

	if tokenCount < b.messageTokens {
		log.Info("skipping observation context addition: threshold not reached", "threshold", b.messageTokens)
		return req.Messages, nil
	}

	rawTailTokens := int((float32(b.messageTokens) * (1 - b.bufferActivation)))

	observations, err := b.repo.GetObservationalMemory(ctx, req.BudgetID, req.UserID, req.ConversationID)
	if err != nil {
		return nil, err
	}

	messages := slices.Clone(req.Messages)
	substituted := 0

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
			messages[startIdx] = sharedModel.AgentMessage{
				Role:     sharedModel.RoleSystem,
				Sequence: om.SequenceStart,
				Content:  llm.TextBlocks(observationsText(om.Observations)),
			}
			messages = slices.Delete(messages, startIdx+1, endIdx+1)
			substituted++
		}

		remainingTokens, _ := b.countTokens(messages)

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
	messages = b.enforceTokenBudget(ctx, messages)

	tokenCount, err = b.countTokens(messages)
	if err != nil {
		log.Warn("failed to count tokens after compaction", "error", err)
	}
	log.Info("prepared context", "tokenCount", tokenCount, "observations", substituted)

	return messages, nil
}

func observationsText(observations []sharedModel.AgentObservations) string {
	priorityToText := map[sharedModel.ObservationPriority]string{
		sharedModel.ObservationPriorityHigh:      "🔴",
		sharedModel.ObservationPriorityMedium:    "🟡",
		sharedModel.ObservationPriorityLow:       "🟢",
		sharedModel.ObservationPriorityCompleted: "✅",
	}
	var b strings.Builder
	for _, obs := range observations {
		fmt.Fprintf(&b, "-%s %s:%s %s\n", priorityToText[obs.Priority], obs.Date, obs.Time, obs.Text)
		if obs.SupportingDetails != nil {
			fmt.Fprintf(&b, "%s\n\n", strings.Join(obs.SupportingDetails, "\n"))
		}
	}
	return b.String()
}
