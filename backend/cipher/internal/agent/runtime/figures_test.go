package agent

import (
	"testing"

	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/llm"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/privacy"
)

func TestAnswerIsNotedWhenAnAmountWasNotLookedUp(t *testing.T) {
	for answer, want := range map[string]string{
		"You have ₹4,200 left of ₹6,000.": "",
		"You have ₹5,200 left.":           "₹5,200 isn't a figure Penny looked up. It may be Penny's own sum or suggestion, so check it before relying on it.",
		"You have ₹7,700 left.":           "₹7,700 isn't a figure Penny looked up. It may be Penny's own sum or suggestion, so check it before relying on it.",
		"You have ₹8,800 left.":           "₹8,800 isn't a figure Penny looked up. It may be Penny's own sum or suggestion, so check it before relying on it.",
	} {
		ctx := testContext(t)
		failed := toolError(sharedModel.ToolCall{ID: "c2"}, "no month 8800")
		r := &run{Agent: &Agent{}, session: privacy.Strict(), span: trace.SpanFromContext(ctx), sequence: 2, req: sharedModel.ChatRequest{Messages: []sharedModel.AgentMessage{
			{Role: sharedModel.RoleSystem, Content: llm.TextBlocks("Write amounts like ₹5,200.")},
			{Role: sharedModel.RoleUser, Sequence: 1, Content: llm.TextBlocks("What is left of my ₹6,000 for food?")},
			{Role: sharedModel.RoleAssistant, Sequence: 2, Content: llm.TextBlocks("Probably ₹7,700, let me look.")},
			{Role: sharedModel.RoleTool, Sequence: 2, ToolResult: &sharedModel.ToolResult{Content: llm.TextBlocks(`{"available":4200}`)}},
			{Role: sharedModel.RoleTool, Sequence: 2, ToolResult: &failed},
		}}}
		r.answer(ctx, sharedModel.StepResult{Text: answer})
		last := r.reply.parts[len(r.reply.parts)-1]
		if want == "" {
			require.Equal(t, sharedModel.MessageTypeText, last.Type, answer)
			continue
		}
		require.Equal(t, sharedModel.MessageTypeNote, last.Type)
		require.Equal(t, want, *last.Content)
	}
}

func TestFiguresNote(t *testing.T) {
	require.Contains(t, figuresNote([]string{"₹1", "₹2"}), "₹1 and ₹2 aren't")
	require.Contains(t, figuresNote([]string{"₹1", "₹2", "₹3"}), "₹1, ₹2 and ₹3 aren't")
	require.Contains(t, figuresNote([]string{"₹1", "₹2", "₹3", "₹4", "₹5"}), "₹1, ₹2, ₹3 and 2 more aren't")
}
