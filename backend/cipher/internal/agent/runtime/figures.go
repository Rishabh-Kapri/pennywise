package agent

import (
	"context"
	"fmt"
	"strings"

	"go.opentelemetry.io/otel/attribute"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/figures"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

// checkFigures puts a note under an answer with amounts that came from neither
// the tools nor the chat. The answer stays as it is: an amount may be the
// model's own sum or advice.
func (r *run) checkFigures(ctx context.Context, answer string) {
	var given figures.Given
	for _, m := range r.req.Messages {
		// What the model said earlier in this run proves nothing.
		if m.Role == sharedModel.RoleSystem || m.Role == sharedModel.RoleAssistant && m.Sequence == r.sequence {
			continue
		}
		for _, block := range m.Content {
			given.Add(block.Text)
		}
		if m.ToolResult != nil && !m.ToolResult.IsError {
			for _, block := range m.ToolResult.Content {
				given.Add(block.Text)
			}
		}
	}
	unsupported := given.Unsupported(answer)
	r.span.SetAttributes(attribute.Int("agent.unsupported_figures", len(unsupported)))
	if len(unsupported) == 0 {
		return
	}
	// Counts only: amounts don't go in logs.
	logger.Logger(ctx).Warn("answer has amounts the tools didn't give", "amounts", len(unsupported), "model", r.req.Model)
	note := figuresNote(unsupported)
	r.reply.addText(sharedModel.MessageTypeNote, note)
	r.reply.publish(ctx, "note", note)
}

// notedFigures is how many amounts a note names.
const notedFigures = 3

func figuresNote(amounts []string) string {
	if len(amounts) == 1 {
		return amounts[0] + " isn't a figure Penny looked up. It may be Penny's own sum or suggestion, so check it before relying on it."
	}
	named, last := amounts[:len(amounts)-1], amounts[len(amounts)-1]
	if len(amounts) > notedFigures {
		named, last = amounts[:notedFigures], fmt.Sprintf("%d more", len(amounts)-notedFigures)
	}
	return strings.Join(named, ", ") + " and " + last +
		" aren't figures Penny looked up. They may be Penny's own sums or suggestions, so check them before relying on them."
}
