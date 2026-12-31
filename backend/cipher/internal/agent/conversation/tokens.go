package conversation

import (
	"math"
	"unicode"

	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

// messageOverhead is what a message's role and markers take.
const messageOverhead = 5

// tokenCounter counts the tokens messages take. Injectable for tests.
type tokenCounter func([]sharedModel.AgentMessage) (int, error)

// countTokens leaves out system messages.
func countTokens(messages []sharedModel.AgentMessage) (int, error) {
	total := 0
	for _, msg := range after(messages, 0) {
		total += messageTokens(msg)
	}
	return total, nil
}

func messageTokens(msg sharedModel.AgentMessage) int {
	total := messageOverhead + EstimateTokens(msg.Reasoning)
	for _, block := range msg.Content {
		total += EstimateTokens(block.Text)
	}
	for _, call := range msg.ToolCalls {
		total += messageOverhead + EstimateTokens(call.Name) + EstimateTokens(string(call.Arguments))
	}
	if msg.ToolResult != nil {
		for _, block := range msg.ToolResult.Content {
			total += EstimateTokens(block.Text)
		}
	}
	return total
}

// EstimateTokens is about how many tokens text takes, on the high side: 2 to
// 30% over Qwen's own count for our prompt, tool definitions and results.
// Models that run at home spend a token on each digit, which counters made for
// others miss.
func EstimateTokens(text string) int {
	total, run, kind := 0.0, 0, ' '
	end := func() {
		switch kind {
		case 'a':
			total += math.Ceil(float64(run) / 6)
		case '.':
			total += math.Ceil(float64(run) / 3)
		case '_': // a single space belongs to the next word
			total += float64(min(run-1, 1))
		case 'n':
			total++
		}
		run = 0
	}
	for _, c := range text {
		next := '.'
		switch {
		case c >= unicode.MaxASCII:
			next = 'u'
			total += 1.5
		case unicode.IsLetter(c):
			next = 'a'
		case unicode.IsDigit(c):
			next = '0'
			total++
		case c == '\n':
			next = 'n'
		case c == ' ' || c == '\t':
			next = '_'
		}
		if next != kind {
			end()
			kind = next
		}
		run++
	}
	end()
	return int(math.Ceil(total * 1.05))
}

// after leaves out system messages and those up to lastSequence.
func after(messages []sharedModel.AgentMessage, lastSequence int) []sharedModel.AgentMessage {
	kept := make([]sharedModel.AgentMessage, 0, len(messages))
	for _, msg := range messages {
		if msg.Role != sharedModel.RoleSystem && msg.Sequence > lastSequence {
			kept = append(kept, msg)
		}
	}
	return kept
}
