package llm

import (
	"strings"

	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

// TextBlocks is text as a message's content.
func TextBlocks(text string) []sharedModel.ContentBlock {
	return []sharedModel.ContentBlock{{Type: "text", Text: text}}
}

// TextMessage is a message with nothing but text.
func TextMessage(role sharedModel.Role, text string) sharedModel.AgentMessage {
	return sharedModel.AgentMessage{Role: role, Content: TextBlocks(text)}
}

// Prompt is the message pair of a one-off call: instructions, then the input.
func Prompt(system, user string) []sharedModel.AgentMessage {
	return []sharedModel.AgentMessage{
		TextMessage(sharedModel.RoleSystem, system),
		TextMessage(sharedModel.RoleUser, user),
	}
}

// JoinText is the text of a message's non-blank text blocks, separated by sep.
func JoinText(blocks []sharedModel.ContentBlock, sep string) string {
	parts := make([]string, 0, len(blocks))
	for _, block := range blocks {
		if block.Type == "text" && block.Text != "" {
			parts = append(parts, block.Text)
		}
	}
	return strings.Join(parts, sep)
}
