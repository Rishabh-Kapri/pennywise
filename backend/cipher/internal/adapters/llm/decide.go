package llmAdapter

import (
	"context"
	"encoding/json"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

const (
	// decideContextWindow fits a budget's categories, the facts and the answer.
	decideContextWindow = 16384
	// decideTokens leaves room to think before answering.
	decideTokens = 4096
)

// AskJSON implements [ports.Decider].
func (a *adapter) AskJSON(ctx context.Context, system, user string, schema json.RawMessage) (string, error) {
	text, _, err := a.ask(ctx, errs.CodeMessagePredictFailed, system, user, func(r *sharedModel.ChatRequest) {
		r.Format = schema
		r.ContextWindow = decideContextWindow
		r.MaxTokens = max(r.MaxTokens, decideTokens)
		if a.cfg.Provider == string(sharedModel.LLMProviderOllama) {
			r.Temperature = predictTemperature
		}
	})
	return text, err
}

// Hide implements [ports.Decider]. A model on the owner's own server sees all.
func (a *adapter) Hide(texts []string) ([]string, func(string) string) {
	return texts, func(answer string) string { return answer }
}

// CategoryText implements [ports.Decider].
func (a *adapter) CategoryText(text string) string { return text }
