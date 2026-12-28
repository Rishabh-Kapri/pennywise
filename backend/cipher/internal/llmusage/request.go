package llmusage

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/llm"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/privacy"
)

// partLimit bounds each part kept of a request.
const partLimit = 40_000

// keptRequest is what a message step sends, for the Jobs page. It is taken
// here, after the privacy filter and right before the provider's client, so it
// can't differ from what went out. Nothing else is kept: a chat has its own
// history, and what a statement, bill or receipt says must go when its document
// does.
func keptRequest(ctx context.Context, purpose sharedModel.LLMUsagePurpose, parts func() []sharedModel.LLMRequestPart) *sharedModel.LLMRequest {
	switch purpose {
	case sharedModel.LLMPurposePipelineCheck, sharedModel.LLMPurposePipelineExtract,
		sharedModel.LLMPurposePipelineVerify, sharedModel.LLMPurposePipelinePredict:
	default:
		return nil
	}
	filter := privacy.FilterFrom(ctx)
	if _, inRun := AgentRunFrom(ctx); !inRun || filter == "" {
		return nil
	}
	kept := parts()
	for i, part := range kept {
		// The database can't hold a zero byte.
		text := []rune(string(bytes.ReplaceAll([]byte(part.Text), []byte{0}, nil)))
		if len(text) > partLimit {
			text = append(text[:partLimit], []rune("\n… cut here; the model got the rest too.")...)
		}
		kept[i].Text = string(text)
	}
	return &sharedModel.LLMRequest{Filter: filter, Parts: kept}
}

func chatParts(req sharedModel.ChatRequest) []sharedModel.LLMRequestPart {
	parts := make([]sharedModel.LLMRequestPart, 0, len(req.Messages))
	for _, message := range req.Messages {
		role := string(message.Role)
		switch message.Role {
		case sharedModel.RoleSystem:
			role = sharedModel.LLMRequestInstructions
		case sharedModel.RoleUser:
			role = sharedModel.LLMRequestMessage
		}
		text := llm.JoinText(message.Content, "\n\n")
		if n := len(message.Images); n > 0 {
			text += fmt.Sprintf("\n[%d pictures]", n)
		}
		parts = append(parts, sharedModel.LLMRequestPart{Role: role, Text: text})
	}
	return parts
}

func decisionParts(req sharedModel.DecisionRequest) []sharedModel.LLMRequestPart {
	var questions bytes.Buffer
	encoder := json.NewEncoder(&questions)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	_ = encoder.Encode(req.Questions) // plain strings can't fail
	return []sharedModel.LLMRequestPart{
		{Role: sharedModel.LLMRequestMessage, Text: req.State.Query},
		{Role: sharedModel.LLMRequestQuestions, Text: questions.String()},
	}
}
