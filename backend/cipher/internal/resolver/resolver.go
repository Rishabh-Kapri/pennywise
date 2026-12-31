// Package resolver builds the client for one of a user's saved models from its
// key: chat, embedding or decisions. It is the only place that decrypts a key
// or picks a provider's client; userllm and the pipeline factory ask it.
package resolver

import (
	"cmp"
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"sync"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/decisions"
	decisionProviders "github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/decisions/providers"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/llm"
	llmProviders "github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/llm/providers"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/client"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/llmusage"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/otelSDK"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/privacy"
	utils "github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

type resolver struct {
	box               *utils.SecretBox
	httpClient        *http.Client // SSRF-safe
	tel               otelSDK.TelemetryProvider
	usage             llmusage.Recorder // nil records nothing
	mu                sync.Mutex
	llmRegistry       map[string]*llm.ObservedLLM
	decisionsRegistry map[string]decisions.Decisions
	embedderRegistry  map[string]client.Embedder
	urls              providerURLs
}

type Resolver interface {
	ResolveLLM(m sharedModel.UserLLMModel) (*llm.ObservedLLM, error)
	ResolveEmbedder(m sharedModel.UserLLMModel) (client.Embedder, error)
	ResolveDecisions(m sharedModel.UserLLMModel) (decisions.Decisions, error)
	// ListModels asks a key's provider which chat models it offers.
	ListModels(ctx context.Context, key sharedModel.UserLLMProvider) ([]sharedModel.ListedLLMModel, error)
}

// NewResolver builds clients that record each call they make with usage
// (llm_usage). A nil usage records nothing.
func NewResolver(
	box *utils.SecretBox,
	httpClient *http.Client,
	tel otelSDK.TelemetryProvider,
	usage llmusage.Recorder,
) Resolver {
	return &resolver{
		box:               box,
		httpClient:        httpClient,
		tel:               tel,
		usage:             usage,
		llmRegistry:       make(map[string]*llm.ObservedLLM),
		decisionsRegistry: make(map[string]decisions.Decisions),
		embedderRegistry:  make(map[string]client.Embedder),
		urls:              hostedURLs,
	}
}

func (r *resolver) cacheKey(m sharedModel.UserLLMModel) string {
	// A client that may see everything must never serve another run.
	// A new key, URL, endpoint, context size or privacy setting is a new client. One client per model, so its
	// usage rows name the model (and get its price).
	key := fmt.Sprintf("%s|%s|%s|%s|%d|%s|%v|%d|%t", m.Provider, m.ProviderID, m.Endpoint, m.BaseURL, m.KeyUpdatedAt.UnixNano(), m.ID, m.Privacy, contextWindow(m), m.ShownAll)
	return base64.StdEncoding.EncodeToString([]byte(key))
}

// contextWindow is the size the owner set, or 0.
func contextWindow(m sharedModel.UserLLMModel) int {
	if m.ContextWindow == nil {
		return 0
	}
	return *m.ContextWindow
}

// cached returns the client an earlier call made for m, or makes one with m's
// decrypted key.
func cached[C any](
	r *resolver,
	clients map[string]C,
	m sharedModel.UserLLMModel,
	build func(apikey string) (C, error),
) (C, error) {
	key := r.cacheKey(m)

	r.mu.Lock()
	defer r.mu.Unlock()

	if client, ok := clients[key]; ok {
		return client, nil
	}
	var zero C
	apikey, err := r.openKey(m)
	if err != nil {
		return zero, err
	}
	client, err := build(apikey)
	if err != nil {
		return zero, err
	}
	clients[key] = client
	return client, nil
}

func (r *resolver) ResolveLLM(m sharedModel.UserLLMModel) (*llm.ObservedLLM, error) {
	return cached(r, r.llmRegistry, m, func(apikey string) (*llm.ObservedLLM, error) { return r.newLLM(m, apikey) })
}

func (r *resolver) newLLM(m sharedModel.UserLLMModel, apikey string) (*llm.ObservedLLM, error) {
	providerType := "cloud"
	if m.Local() {
		providerType = llm.LocalProvider
	}

	var client llm.LLM
	var err error
	window := 0
	switch m.Provider {
	case sharedModel.LLMProviderOpenAI:
		client, err = llmProviders.NewOpenAIClientWithKey(apikey)
	case sharedModel.LLMProviderAnthropic:
		client, err = llmProviders.NewAnthropicClientWithKey(apikey)
	case sharedModel.LLMProviderOpenRouter:
		client, err = llmProviders.NewOpenRouterClientWithKey(apikey)
	case sharedModel.LLMProviderOllama:
		window = cmp.Or(contextWindow(m), llmProviders.OllamaContextWindow)
		client, err = llmProviders.NewUserOllamaClient(m.BaseURL, apikey, r.httpClient, contextWindow(m))
	case sharedModel.LLMProviderLumo:
		client, err = llmProviders.NewLumoClient(m.BaseURL, apikey, r.httpClient)
	default:
		err = errs.New(errs.CodeAIProviderNotConfigured, "unsupported provider %q", m.Provider)
	}
	if err != nil {
		return nil, err
	}

	if m.Local() {
		client = ownServer{client}
	}
	return llm.NewObservedLLM(llmusage.WrapLLM(client, usageKey(m), r.usage), r.tel, providerType).
		WithContextWindow(window).
		WithPrivacy(func(ctx context.Context) *privacy.Session {
			return privacy.ForModel(ctx, m, llmusage.PurposeFrom(ctx, sharedModel.LLMPurposeOther))
		}), nil
}

// usageKey says which saved model, on whose key, a call ran on, for its
// llm_usage rows.
func usageKey(m sharedModel.UserLLMModel) llmusage.Key {
	return llmusage.Key{Provider: m.Provider, OwnerID: m.UserID, ModelID: m.ID}
}

// openKey decrypts the model's key. A self-hosted Ollama may have none.
func (r *resolver) openKey(m sharedModel.UserLLMModel) (string, error) {
	if len(m.APIKeyEncrypted) == 0 {
		return "", nil
	}
	if r.box == nil {
		return "", utils.ErrSecretBoxKeyMissing
	}
	key, err := r.box.Open(m.APIKeyEncrypted)
	if err != nil {
		return "", fmt.Errorf("decrypting key: %w", err)
	}
	return key, nil
}

func (r *resolver) ResolveEmbedder(m sharedModel.UserLLMModel) (client.Embedder, error) {
	return cached(r, r.embedderRegistry, m, func(apikey string) (client.Embedder, error) {
		embedder, err := client.NewUserEmbedder(m.Provider, m.BaseURL, apikey, r.httpClient)
		if err != nil {
			return nil, err
		}
		return maskedEmbedder{tracedEmbedder{llmusage.WrapEmbedder(embedder, usageKey(m), r.usage), r.tracer(m)}, m.UserID, m.Local()}, nil
	})
}

func (r *resolver) ResolveDecisions(m sharedModel.UserLLMModel) (decisions.Decisions, error) {
	return cached(r, r.decisionsRegistry, m, func(apikey string) (decisions.Decisions, error) {
		// Any key can be used with a decisions endpoint, whichever provider it's for.
		client, err := decisionProviders.NewOpenRouterClient(m.Endpoint, apikey, r.httpClient)
		if err != nil {
			return nil, err
		}
		return maskedDecisions{tracedDecisions{llmusage.WrapDecisions(client, usageKey(m), r.usage), r.tracer(m)}, m}, nil
	})
}
