package run

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"

	agentPrompts "github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/context"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/llm"
	agent "github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/runtime"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/llmusage"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/transport"
	utils "github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// titleMaxTokens must leave room for reasoning-capable models, which draw their
// internal tokens from the same budget. Too small a value returns empty output.
const titleMaxTokens = 128

// fallbackTitleMaxChars bounds the truncated-message title used when the title
// model is unavailable.
const fallbackTitleMaxChars = 60

// Titles names conversations after their first message.
type Titles struct {
	LLMResolver llm.LLMResolver
	// Model is the "provider/model" that titles conversations. When empty the
	// resolver's default provider and model are used.
	Model        string
	PennywiseAPI *transport.Client
	Events       *agent.ChatEvents
}

// update titles the conversation from message and shows the title in the chat.
// A failure is logged: a conversation can do without a title.
func (t Titles) update(ctx context.Context, budgetID, userID, conversationID uuid.UUID, message string) {
	log := logger.Logger(ctx)

	// Falling back to a truncated first message keeps the conversation
	// labelled when the title model is unavailable or misconfigured.
	title := fallbackTitle(message)

	if generated, err := t.generate(ctx, message); err != nil {
		log.Error("error while generating title, using fallback", "status", errs.StatusOf(err))
	} else if generated != "" {
		title = generated
	}

	if title == "" {
		return
	}

	url := fmt.Sprintf("/api/agent/conversations/%s", conversationID)
	if _, err := transport.Patch[any](ctx, t.PennywiseAPI, url, nil, map[string]any{"title": title}); err != nil {
		log.Error("error while patching title", "status", errs.StatusOf(err))
		return
	}

	t.Events.Publish(
		utils.DetachedRequestContext(ctx), budgetID, userID, conversationID.String(), "", "title_update", title,
	)
}

// generate asks the title model for a short conversation title. It returns
// an empty string with no error when the model produced nothing usable, so the
// caller can fall back without treating it as a failure.
func (t Titles) generate(ctx context.Context, message string) (string, error) {
	titleReq := titleChatRequest(t.Model, message)

	client, model, err := t.LLMResolver.Resolve(ctx, titleReq.Provider, titleReq.Model)
	if err != nil {
		return "", fmt.Errorf("resolving title model %q: %w", t.Model, err)
	}
	titleReq.Model = model

	titleRes, err := client.Chat(llmusage.WithPurpose(ctx, sharedModel.LLMPurposeTitle), titleReq, nil)
	if err != nil {
		return "", fmt.Errorf("title model call: %w", err)
	}
	return strings.TrimSpace(messageText(titleRes.Message.Content)), nil
}

// fallbackTitle derives a title from the user's own message so a provider
// failure leaves the conversation labelled rather than permanently untitled.
func fallbackTitle(message string) string {
	title := strings.Join(strings.Fields(message), " ")
	if runes := []rune(title); len(runes) > fallbackTitleMaxChars {
		return string(runes[:fallbackTitleMaxChars]) + "..."
	}
	return title
}

// titleChatRequest builds the title request. The configured model is
// "provider/model", but a bare "model" is accepted and resolves against the
// registry's default provider — indexing a split blindly used to panic here.
func titleChatRequest(model, message string) sharedModel.ChatRequest {
	provider, modelName, found := strings.Cut(strings.TrimSpace(model), "/")
	if !found {
		// No provider prefix: treat the whole value as a model name and let the
		// resolver pick the provider. An empty value resolves to both defaults.
		provider, modelName = "", provider
	}

	return sharedModel.ChatRequest{
		Provider:  provider,
		Model:     modelName,
		MaxTokens: titleMaxTokens,
		Messages:  llm.Prompt(agentPrompts.TitleGenerationPrompt, message),
	}
}
