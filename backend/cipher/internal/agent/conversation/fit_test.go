package conversation

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

func TestEstimateTokens(t *testing.T) {
	// Qwen3's own counts.
	for text, want := range map[string]int{
		"e555fae6-3790-46eb-917e-8830a17809d2":                                  34,
		"start_date must be a date like 2026-04-30.":                            19,
		`{"as_of":"2026-12-30","result":{"name":"Groceries","amount":-138771}}`: 31,
	} {
		got := EstimateTokens(text)
		require.GreaterOrEqual(t, got, want-1, text)
		require.LessOrEqual(t, got, want*3/2, text)
	}
	require.Zero(t, EstimateTokens(""))
}

func TestFitKeepsTheQuestion(t *testing.T) {
	big := strings.Repeat("row 12345, ", 300)
	small := func(s string) int { return messageTokens(textMessage(sharedModel.RoleUser, 1, s)) }
	messages := []sharedModel.AgentMessage{
		textMessage(sharedModel.RoleSystem, 0, big),
		textMessage(sharedModel.RoleUser, 1, "old question"),
		toolCallMessage(2, "a"), toolResultMessage(2, "a", big),
		textMessage(sharedModel.RoleAssistant, 2, "old answer"),
		textMessage(sharedModel.RoleUser, 3, "the question"),
		toolCallMessage(4, "b"), toolResultMessage(4, "b", big),
		toolCallMessage(4, "c"), toolResultMessage(4, "c", big),
	}
	one := messageTokens(messages[3])
	texts := func(budget int) string {
		t.Helper()
		out := Fit(messages, 3, budget)
		assertToolCallsAnswered(t, out)
		got, _ := countTokens(out)
		require.LessOrEqual(t, got, budget)
		var all []string
		for _, m := range out {
			if m.ToolResult != nil {
				all = append(all, m.ToolResult.Content[0].Text)
			} else if len(m.Content) > 0 {
				all = append(all, m.Content[0].Text)
			}
		}
		return strings.Join(all, "|")
	}
	full := texts(4 * one)
	require.Equal(t, 4, strings.Count(full, big))

	earlier := texts(2*one + 200)
	require.Contains(t, earlier, "old answer", "only its result went")
	require.Equal(t, 1, strings.Count(earlier, toolResultPlaceholder))

	run := texts(one + 200)
	require.Contains(t, run, "the question")
	require.True(t, strings.HasSuffix(run, big), "the newest result is what the model has to read next")

	tight := texts(one/2 + small("the question"))
	require.Contains(t, tight, "the question")
	require.NotContains(t, tight, "old question")
	require.Contains(t, tight, "cut here")
	require.Equal(t, big, messages[3].ToolResult.Content[0].Text, "the run keeps everything")
}
