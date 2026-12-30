package conversation

import (
	"slices"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/llm"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

const cutResultNote = "\n[cut here: too long to show in full. Ask for fewer rows, a shorter period or a total.]"

// Fit returns a copy of messages that takes at most budget tokens, not counting
// system messages. A server that gets more drops messages without a word, the
// user's question too.
//
// What goes first is what the model misses least: results of earlier turns,
// then those turns, then this run's older results, and at last the end of the
// newest results. The messages from sequence current on are this run's: its
// question and every call stay, each with a result.
func Fit(messages []sharedModel.AgentMessage, current, budget int) []sharedModel.AgentMessage {
	out := slices.Clone(messages)
	total, _ := countTokens(out)
	if total <= budget {
		return out
	}
	replace := func(i int, text string) {
		before := messageTokens(out[i])
		result := *out[i].ToolResult
		result.Content = llm.TextBlocks(text)
		out[i].ToolResult = &result
		total += messageTokens(out[i]) - before
	}
	// The results the model hasn't answered yet are the ones at the end.
	newest := len(out)
	for newest > 0 && out[newest-1].ToolResult != nil {
		newest--
	}
	shrink := func(from func(sharedModel.AgentMessage) bool) {
		for i := 0; i < newest && total > budget; i++ {
			if out[i].ToolResult != nil && from(out[i]) && messageTokens(out[i]) > messageOverhead+EstimateTokens(toolResultPlaceholder) {
				replace(i, toolResultPlaceholder)
			}
		}
	}

	shrink(func(m sharedModel.AgentMessage) bool { return m.Sequence < current })
	for total > budget {
		// A whole turn at a time, so no call loses its result.
		first := slices.IndexFunc(out, func(m sharedModel.AgentMessage) bool {
			return m.Role != sharedModel.RoleSystem && m.Sequence < current
		})
		if first < 0 {
			break
		}
		sequence := out[first].Sequence
		out = slices.DeleteFunc(out, func(m sharedModel.AgentMessage) bool {
			gone := m.Role != sharedModel.RoleSystem && m.Sequence == sequence
			if gone {
				total -= messageTokens(m)
				newest--
			}
			return gone
		})
	}
	shrink(func(sharedModel.AgentMessage) bool { return true })

	for total > budget {
		longest := -1
		for i := newest; i < len(out); i++ {
			if longest < 0 || messageTokens(out[i]) > messageTokens(out[longest]) {
				longest = i
			}
		}
		if longest < 0 {
			break
		}
		text := llm.JoinText(out[longest].ToolResult.Content, "\n\n")
		keep := len(text) * 3 / 4
		if keep < 400 {
			break
		}
		for keep > 0 && text[keep]&0xC0 == 0x80 { // not inside a character
			keep--
		}
		replace(longest, text[:keep]+cutResultNote)
	}
	return out
}
