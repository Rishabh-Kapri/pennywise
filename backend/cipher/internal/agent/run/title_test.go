package run

import (
	"strings"
	"testing"
)

func TestTitleUsesTheChatsModel(t *testing.T) {
	req := titleChatRequest("ollama", "gemma4:12b", "How much did I spend on groceries?")
	if req.Provider != "ollama" || req.Model != "gemma4:12b" || req.MaxTokens != titleMaxTokens || len(req.Messages) != 2 {
		t.Fatalf("title request = %+v", req)
	}
	if req.ReasoningEffort != "low" {
		t.Error("a local thinking model would use the whole title up on its reasoning")
	}
	if req := titleChatRequest("openai", "gpt-4o", "hi"); req.ReasoningEffort != "" {
		t.Error("gpt-4o refuses a reasoning setting")
	}
}

func TestFallbackTitle(t *testing.T) {
	tests := []struct {
		name    string
		message string
		want    string
	}{
		{
			name:    "short message used verbatim",
			message: "How much did I spend?",
			want:    "How much did I spend?",
		},
		{
			name:    "whitespace collapsed",
			message: "  How   much\ndid I spend?  ",
			want:    "How much did I spend?",
		},
		{
			name:    "empty message yields no title",
			message: "   ",
			want:    "",
		},
		{
			name:    "long message truncated",
			message: strings.Repeat("a", fallbackTitleMaxChars+10),
			want:    strings.Repeat("a", fallbackTitleMaxChars) + "...",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := fallbackTitle(tc.message); got != tc.want {
				t.Errorf("fallbackTitle() = %q, want %q", got, tc.want)
			}
		})
	}
}

// Truncation must not split a multi-byte rune, which byte slicing would.
func TestFallbackTitleTruncatesOnRuneBoundary(t *testing.T) {
	message := strings.Repeat("₹", fallbackTitleMaxChars+10)

	got := fallbackTitle(message)

	want := strings.Repeat("₹", fallbackTitleMaxChars) + "..."
	if got != want {
		t.Errorf("fallbackTitle() = %q, want %q", got, want)
	}
}
