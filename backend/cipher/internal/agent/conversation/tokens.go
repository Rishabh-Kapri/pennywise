package conversation

import (
	"encoding/json"

	"github.com/pkoukk/tiktoken-go"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

const (
	defaultTokenEncoding = "cl100k_base"
	tiktokenMultiplier   = 1.4
)

// tokenCounter counts the tokens messages take. Injectable so budget
// enforcement can be tested without tiktoken, which fetches its encoding file
// over the network on first use.
type tokenCounter func([]sharedModel.AgentMessage) (int, error)

type tokenCountMessage struct {
	Role       sharedModel.Role           `json:"role"`
	Content    []sharedModel.ContentBlock `json:"content,omitempty"`
	ToolCalls  []sharedModel.ToolCall     `json:"toolCalls,omitempty"`
	ToolResult *sharedModel.ToolResult    `json:"toolResult,omitempty"`
}

func countTokens(messages []sharedModel.AgentMessage) (int, error) {
	tkm, err := tiktoken.GetEncoding(defaultTokenEncoding)
	if err != nil {
		return 0, errs.Wrap(errs.CodeInternalError, "failed to get token encoding", err)
	}

	counted := after(messages, 0)
	tokenMessages := make([]tokenCountMessage, 0, len(counted))
	for _, msg := range counted {
		tokenMessages = append(tokenMessages, tokenCountMessage{
			Role:       msg.Role,
			Content:    msg.Content,
			ToolCalls:  msg.ToolCalls,
			ToolResult: msg.ToolResult,
		})
	}
	payload, err := json.Marshal(tokenMessages)
	if err != nil {
		return 0, errs.Wrap(errs.CodeInternalError, "failed to marshal messages to count tokens", err)
	}

	tokens := tkm.Encode(string(payload), nil, nil)
	return int(tiktokenMultiplier * float32(len(tokens))), nil // tiktoken undercounts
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
