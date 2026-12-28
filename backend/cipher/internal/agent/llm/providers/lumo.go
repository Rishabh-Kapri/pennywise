package providers

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/llm"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/httpclient"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

const lumoPremiumQuotaMessage = "you have reached your daily quota for premium models"

type lumoClient struct {
	responses *openAIClient
}

func shouldUseLumoLite(model, message string) bool {
	return model != "lumo-lite" && strings.Contains(strings.ToLower(message), lumoPremiumQuotaMessage)
}

func lumoChunkHasOutput(chunk sharedModel.StreamChunk) bool {
	switch chunk.Type {
	case sharedModel.ChunkEventStarted:
		return false
	case sharedModel.ChunkEventText, sharedModel.ChunkEventReasoning:
		return chunk.Text != ""
	default:
		return true
	}
}

func (c *lumoClient) Chat(ctx context.Context, req sharedModel.ChatRequest, conversationID *string) (*sharedModel.ChatResponse, error) {
	res, err := c.responses.Chat(ctx, req, conversationID)
	if err == nil || ctx.Err() != nil || !shouldUseLumoLite(req.Model, err.Error()) {
		return res, err
	}
	logger.Logger(ctx).Warn("Lumo premium quota reached; retrying with lumo-lite")
	req.Model = "lumo-lite"
	return c.responses.Chat(ctx, req, nil)
}

func (c *lumoClient) Stream(ctx context.Context, req sharedModel.ChatRequest, conversationID *string) <-chan sharedModel.StreamChunk {
	out := make(chan sharedModel.StreamChunk)
	go func() {
		defer close(out)
		upstream := c.responses.Stream(ctx, req, nil)
		var quotaError *sharedModel.StreamChunk
		hasOutput := false

		for chunk := range upstream {
			if chunk.Type == sharedModel.ChunkEventError && !hasOutput && shouldUseLumoLite(req.Model, chunk.Text) {
				quotaError = &chunk
				continue
			}
			if quotaError != nil {
				if !lumoChunkHasOutput(chunk) {
					continue
				}
				select {
				case out <- *quotaError:
				case <-ctx.Done():
					return
				}
				quotaError = nil
			}
			if lumoChunkHasOutput(chunk) {
				hasOutput = true
			}
			select {
			case out <- chunk:
			case <-ctx.Done():
				return
			}
		}
		if quotaError == nil || ctx.Err() != nil {
			return
		}
		logger.Logger(ctx).Warn("Lumo premium quota reached; retrying stream with lumo-lite")
		req.Model = "lumo-lite"

		for chunk := range c.responses.Stream(ctx, req, nil) {
			select {
			case out <- chunk:
			case <-ctx.Done():
				return
			}
		}
	}()
	return out
}

// NewLumoClient connects to a user's lumo-tamer at baseURL using the shared
// Responses API adapter. httpClient must refuse private addresses
// (internal/userllm), since the URL is user input; nil uses a plain client.
func NewLumoClient(baseURL, apiKey string, httpClient *http.Client) (llm.LLM, error) {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	parsed, err := url.Parse(baseURL)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") ||
		parsed.RawQuery != "" ||
		parsed.Fragment != "" {
		return nil, errs.New(
			errs.CodeInternalError,
			"the lumo base URL must be an absolute HTTP(S) URL without query or fragment",
		)
	}
	// Accept server roots and conventional OpenAI-compatible /v1 base URLs.
	baseURL = strings.TrimSuffix(baseURL, "/v1")
	engine := httpclient.NewHttpTransport(baseURL)
	if httpClient != nil {
		engine = httpclient.NewHttpTransportWithClient(baseURL, httpClient)
	}
	return &lumoClient{responses: newResponsesClient("lumo", engine, apiKey)}, nil
}
