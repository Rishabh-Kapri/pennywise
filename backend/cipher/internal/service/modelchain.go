package service

import (
	"context"
	"strings"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/llm"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/llmusage"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/userllm"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/privacy"
)

// ModelChain calls the budget owner's chat models, falling back from one
// provider to the next.
type ModelChain struct {
	Resolver llm.LLMResolver
	// CallTimeout bounds each call (CIPHER_LLM_CALL_TIMEOUT).
	CallTimeout time.Duration
}

// cloudMaxOutputTokens bounds the output budget requested from hosted providers.
// Ollama maps the cap to num_predict, a soft generation ceiling where an
// oversized value costs nothing, so local targets keep whatever the caller asked
// for. Hosted APIs instead validate it (max_output_tokens / max_tokens) against
// the model's own limit and reject anything above it — Claude Haiku 4.5 tops out
// near 64k, GPT-4o at 16k — and some reserve quota against the requested figure.
// The pipeline's largest real response is a small JSON object, so this ceiling is
// still ample.
const cloudMaxOutputTokens = 8192

// localLLMProviders serve models on infrastructure we run, where the token cap
// is advisory. Everything else is treated as a hosted API.
var localLLMProviders = map[string]bool{"ollama": true}

// chat runs the request against each configured pipeline provider in
// order, returning the first successful response. Any failure — the provider
// isn't configured, the host is unreachable, the call times out — moves on to
// the next target, so a local ollama outage no longer stalls the whole pipeline.
//
// Falling through on *every* error (rather than only transport errors) is
// deliberate: one extra call to the next provider is cheaper than a failed
// request. When every target fails the last error is returned.
func (c *ModelChain) chat(
	ctx context.Context,
	step string,
	req sharedModel.ChatRequest,
	safe ...func() sharedModel.ChatRequest,
) (*sharedModel.ChatResponse, error) {
	log := logger.Logger(ctx)
	// "parse:extract" is recorded in llm_usage as purpose "parse_extract".
	ctx = llmusage.WithPurpose(ctx, sharedModel.LLMUsagePurpose(strings.ReplaceAll(step, ":", "_")))

	// The chain is the budget owner's own providers, in their order.
	targets, err := c.Resolver.Targets(ctx)
	if err != nil {
		return nil, err
	}
	if len(targets) == 0 {
		return nil, userllm.ErrNotConfigured
	}

	var lastErr error
	for _, target := range targets {
		lc, model, err := c.Resolver.Resolve(ctx, target.Provider, target.Model)
		if err != nil {
			// Provider has no API key / isn't registered — skip to the next.
			log.Warn("pipeline provider unavailable, trying next",
				"step", step, "provider", target.Provider, "status", errs.StatusOf(err))
			lastErr = err
			continue
		}

		req, callCtx := req, ctx
		if len(safe) > 0 && lc.Privacy(ctx).Redacts() {
			if req = safe[0](); len(req.Messages) == 0 {
				lastErr = privacy.ErrNotRebuilt
				continue
			}
			callCtx = privacy.WithRebuilt(ctx)
		}
		req.Provider = target.Provider
		req.Model = model
		if !localLLMProviders[target.Provider] && req.MaxTokens > cloudMaxOutputTokens {
			req.MaxTokens = cloudMaxOutputTokens
		}

		chatCtx, chatCancel := context.WithTimeout(callCtx, c.CallTimeout)
		res, err := lc.Chat(chatCtx, req, nil)
		chatCancel()
		if err != nil {
			log.Warn("pipeline provider call failed, trying next",
				"step", step, "provider", target.Provider, "model", model, "status", errs.StatusOf(err))
			lastErr = err
			continue
		}

		log.Info("pipeline llm call succeeded",
			"step", step, "provider", target.Provider, "model", model,
			"inputTokens", res.Usage.InputTokens, "outputTokens", res.Usage.OutputTokens)
		return res, nil
	}

	return nil, errs.Wrap(errs.CodeInternalError,
		"all email pipeline providers failed for step "+step, lastErr)
}
