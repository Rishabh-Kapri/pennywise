package llmusage

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/llm"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/privacy"

	"github.com/google/uuid"
)

// Watched is one model call as it left, after the privacy filter, and what came
// back before anything was put back into it.
type Watched struct {
	Purpose      sharedModel.LLMUsagePurpose  `json:"purpose"`
	Provider     sharedModel.LLMProviderName  `json:"provider"`
	Model        string                       `json:"model"`
	ModelID      uuid.UUID                    `json:"-"`
	Filter       sharedModel.LLMPrivacyMode   `json:"filter,omitempty"`
	Parts        []sharedModel.LLMRequestPart `json:"parts"`
	Reply        string                       `json:"reply,omitempty"`
	Error        string                       `json:"error,omitempty"`
	LatencyMs    int                          `json:"latencyMs"`
	InputTokens  *int                         `json:"inputTokens,omitempty"`
	OutputTokens *int                         `json:"outputTokens,omitempty"`
	CostMicros   *int64                       `json:"costMicros,omitempty"`
}

type watchKey struct{}

// WithWatch hands each model call made under ctx to see, for the person who
// asked to look on. Nothing here is saved.
func WithWatch(ctx context.Context, see func(Watched)) context.Context {
	return context.WithValue(ctx, watchKey{}, see)
}

func watch(ctx context.Context, row sharedModel.LLMUsage, key Key, parts func() []sharedModel.LLMRequestPart, reply string) {
	see, ok := ctx.Value(watchKey{}).(func(Watched))
	if !ok {
		return
	}
	w := Watched{
		Purpose: row.Purpose, Provider: key.Provider, Model: row.Model, ModelID: key.ModelID, Filter: privacy.FilterFrom(ctx),
		Parts: parts(), Reply: reply, LatencyMs: row.LatencyMs, InputTokens: row.InputTokens, OutputTokens: row.OutputTokens, CostMicros: row.CostMicros,
	}
	if row.Error != nil {
		w.Error = *row.Error
	}
	see(w)
}

func replyText(res *sharedModel.ChatResponse) string {
	if res == nil {
		return ""
	}
	return llm.JoinText(res.Message.Content, "\n")
}
