package handler

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

const stuckLine = "Actually, I'll try to get the summary for the \"Bank (Salary)\" account for the whole year 2026.\n"

func TestCutRepeats(t *testing.T) {
	text, stuck := cutRepeats("Let me see. ₹ " + strings.Repeat(stuckLine, 9) + stuckLine[:40])
	require.True(t, stuck)
	require.Less(t, len(text), 3*len(stuckLine))
	require.Contains(t, text, "Let me see. ₹ Actually")

	var rows, steps strings.Builder
	for i := range 60 {
		fmt.Fprintf(&rows, "| Groceries and household | ₹%d |\n", 100+i*7)
		fmt.Fprintf(&steps, "Next I'll look at the payments of day %d of the month.\n", i)
	}
	for name, fine := range map[string]string{
		"a table":       rows.String(),
		"a rule":        "| Name | Amount |\n|" + strings.Repeat("-", 900) + "|",
		"similar steps": steps.String(),
		"said twice":    strings.Repeat(strings.Repeat("I need the total of all of the salary payments. ", 1)+strings.Repeat("Then the rest. ", 3), 2),
		"short":         "Yes. Yes. Yes. Yes. Yes. Yes.",
	} {
		got, stuck := cutRepeats(fine)
		require.False(t, stuck, name)
		require.Equal(t, fine, got, name)
	}
}

func TestProcessStreamStopsAModelThatRepeatsItself(t *testing.T) {
	for _, kind := range []sharedModel.ChunkEvent{sharedModel.ChunkEventReasoning, sharedModel.ChunkEventText} {
		ctx, cancel := context.WithCancel(context.Background())
		events := make(chan sharedModel.StreamChunk)
		go func() { // never ends by itself
			for {
				for _, word := range strings.SplitAfter(stuckLine, " ") {
					select {
					case events <- sharedModel.StreamChunk{Type: kind, Text: word}:
					case <-ctx.Done():
						return
					}
				}
			}
		}()
		shown := 0
		count := func(delta string) { shown += len(delta) }
		step := ProcessStream(ctx, &sharedModel.ChatRequest{}, events, StreamHandler{OnTextDelta: count, OnReasoningDelta: count})
		cancel()
		require.Equal(t, sharedModel.StopReasonRepeating, step.StopReason)
		require.NoError(t, step.Err)
		require.Less(t, shown, 1000, "stopped soon")
		require.Less(t, len(step.Text+step.Reasoning), 3*len(stuckLine), "and only one copy is kept")
	}
}
