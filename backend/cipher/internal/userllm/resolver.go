// Package userllm resolves model clients from the budget owner's own AI setup:
// their keys (user_llm_providers) and the models they run with them
// (user_llm_models). Nothing falls back to the server's own keys: a user with
// no usable chat model gets AI_PROVIDER_NOT_CONFIGURED.
package userllm

import (
	"cmp"
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/decisions"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/llm"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/llmusage"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/resolver"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/privacy"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"

	"github.com/google/uuid"
)

// ErrNotConfigured is what callers see when the owner has no usable provider.
var ErrNotConfigured = errs.New(errs.CodeAIProviderNotConfigured,
	"no AI provider configured: add one in Settings → AI")

type Resolver struct {
	models  repository.UserLLMModelRepository
	keys    repository.UserLLMProviderRepository
	clients resolver.Resolver

	mu    sync.Mutex
	cache map[uuid.UUID]cachedRegistry // budget id → clients
}

type cachedRegistry struct {
	fingerprint string
	// tasks holds the clients for each task: only the models whose privacy
	// settings allow it. A task no model may do is missing.
	tasks map[model.LLMPrivacyTask]taskClients
}

type taskClients struct {
	registry llm.LLMResolver
	// saved maps "provider|slug" to the owner's saved chat model, so a caller
	// can only name a model the owner saved (and priced), never any slug.
	saved map[string]model.UserLLMModel
}

// New builds a Resolver. clients builds each model's client from its key.
func New(
	models repository.UserLLMModelRepository,
	keys repository.UserLLMProviderRepository,
	clients resolver.Resolver,
) *Resolver {
	return &Resolver{
		models:  models,
		keys:    keys,
		clients: clients,
		cache:   map[uuid.UUID]cachedRegistry{},
	}
}

// ErrModelUnavailable is a named model the owner hasn't saved, has switched off
// or keeps off this task.
var ErrModelUnavailable = errs.New(errs.CodeInvalidArgument,
	"this model isn't set up in Settings → AI, or isn't allowed for this")

// lumoFallback is what a Lumo server is asked for once its premium quota is
// used up. It is never saved.
const (
	lumo         = model.LLMProviderLumo
	lumoFallback = "lumo-lite"
)

// Resolve returns the owner's chat client for a model. A model named with its
// provider is that model or ErrModelUnavailable, never another one: someone who
// picked a model on their own server must not end up on a cloud one. Without a
// name it is the provider's first saved model, else the owner's default. Models
// whose privacy settings keep them off the task ctx is labelled with don't count.
func (r *Resolver) Resolve(ctx context.Context, provider, model string) (*llm.ObservedLLM, string, error) {
	clients, err := r.clientsFor(ctx)
	if err != nil {
		return nil, "", err
	}
	if provider != "" && model != "" {
		// A named model must be one the owner saved. Its own client records
		// usage against that exact model, so its price applies.
		if row, ok := clients.saved[provider+"|"+model]; ok {
			client, err := r.clients.ResolveLLM(row)
			return client, row.Slug, err
		}
		if provider == string(lumo) && model == lumoFallback {
			if client, resolved, err := clients.registry.Resolve(ctx, provider, model); err == nil {
				return client, resolved, nil
			}
		}
		return nil, "", ErrModelUnavailable
	}
	if provider != "" {
		if client, resolved, err := clients.registry.Resolve(ctx, provider, model); err == nil {
			return client, resolved, nil
		}
	}
	return clients.registry.Resolve(ctx, "", "")
}

func (r *Resolver) Targets(ctx context.Context) ([]llm.Target, error) {
	clients, err := r.clientsFor(ctx)
	if err != nil {
		return nil, err
	}
	return clients.registry.Targets(ctx)
}

// clientsFor returns the owner's chat clients for the task ctx is labelled
// with: one per key, using that key's first chat model, with the default chat
// model's key first.
func (r *Resolver) clientsFor(ctx context.Context) (taskClients, error) {
	cached, err := r.cachedFor(ctx)
	if err != nil {
		return taskClients{}, err
	}
	clients, ok := cached.tasks[llmusage.PurposeFrom(ctx, model.LLMPurposeOther).PrivacyTask()]
	if !ok {
		return taskClients{}, privacy.ErrNotAllowed
	}
	return clients, nil
}

func (r *Resolver) cachedFor(ctx context.Context) (cachedRegistry, error) {
	budgetID, err := utils.BudgetIDFromContext(ctx)
	if err != nil {
		return cachedRegistry{}, errs.Wrap(errs.CodeInternalError, "resolving AI provider without a budget", err)
	}
	rows, err := r.models.ListUsableForBudget(ctx, budgetID, model.LLMModelChat)
	if err != nil {
		return cachedRegistry{}, errs.Wrap(errs.CodeInternalError, "loading AI models", err)
	}
	if len(rows) == 0 {
		return cachedRegistry{}, ErrNotConfigured
	}

	fingerprint := fingerprintOf(rows)
	r.mu.Lock()
	cached, ok := r.cache[budgetID]
	r.mu.Unlock()
	if ok && cached.fingerprint == fingerprint {
		return cached, nil
	}

	if _, ok := r.build(ctx, rows); !ok {
		return cachedRegistry{}, ErrNotConfigured
	}
	built := cachedRegistry{fingerprint: fingerprint, tasks: map[model.LLMPrivacyTask]taskClients{}}
	for _, task := range model.LLMPrivacyTasks {
		permitted := make([]model.UserLLMModel, 0, len(rows))
		for _, row := range rows {
			if row.PrivacyRule(task).Mode != model.LLMPrivacyOff {
				permitted = append(permitted, row)
			}
		}
		if clients, ok := r.build(ctx, permitted); ok {
			built.tasks[task] = clients
		}
	}
	r.mu.Lock()
	r.cache[budgetID] = built
	r.mu.Unlock()
	return built, nil
}

// build makes a client per key from rows. It's false when no row gives a
// working one.
func (r *Resolver) build(ctx context.Context, rows []model.UserLLMModel) (taskClients, bool) {
	saved := make(map[string]model.UserLLMModel, len(rows))
	entries := map[string]llm.RegistryEntry{}
	order := make([]string, 0, len(rows))
	for _, row := range rows {
		name := string(row.Provider)
		saved[name+"|"+row.Slug] = row
		if _, seen := entries[name]; seen {
			continue // rows come default first, so the key's first model wins
		}
		client, err := r.clients.ResolveLLM(row)
		if err != nil {
			// One broken key (e.g. undecryptable after a key rotation) must not
			// take the others down.
			logger.Logger(ctx).Warn("skipping AI provider", "provider", row.Provider, "error", err)
			continue
		}
		entries[name] = llm.RegistryEntry{Client: client, DefaultModel: row.Slug}
		order = append(order, name)
	}
	if len(order) == 0 {
		return taskClients{}, false
	}
	return taskClients{registry: llm.NewLLMRegistry(entries, order), saved: saved}, true
}

// fingerprintOf changes whenever a model or its key is added, removed, edited
// or reordered.
func fingerprintOf(rows []model.UserLLMModel) string {
	var b strings.Builder
	for _, row := range rows {
		fmt.Fprintf(&b, "%s@%d/%d;", row.ID, row.UpdatedAt.UnixNano(), row.KeyUpdatedAt.UnixNano())
	}
	return b.String()
}

// Test makes a tiny call to a model with the owner's saved key for
// req.Provider: a one-word chat for a chat model, a one-question decision for a
// decision model. With req.ModelID set, the outcome is recorded on that model.
// A failing model is ok=false, not an error; errors are for a missing key or
// budget.
func (r *Resolver) Test(
	ctx context.Context,
	req model.TestUserLLMModelRequest,
) (*model.TestUserLLMModelResponse, error) {
	budgetID, err := utils.BudgetIDFromContext(ctx)
	if err != nil {
		return nil, err
	}
	key, err := r.keys.GetForBudget(ctx, budgetID, req.Provider)
	if err != nil {
		return nil, err
	}

	res := &model.TestUserLLMModelResponse{Model: req.Slug}
	started := time.Now()
	callCtx, cancel := context.WithTimeout(llmusage.WithPurpose(ctx, model.LLMPurposeModelTest), 30*time.Second)
	m := keyModel(key, req)
	switch req.Kind {
	case model.LLMModelChat:
		res.Model, err = r.testChat(callCtx, m)
	case model.LLMModelDecision:
		res.Model, err = r.testDecision(callCtx, m)
	case model.LLMModelEmbedding:
		res.Model, err = r.testEmbedding(callCtx, m)
	default:
		err = fmt.Errorf("unknown model kind %q", req.Kind)
	}
	cancel()
	res.LatencyMs = time.Since(started).Milliseconds()
	res.OK = err == nil
	if err != nil {
		res.Error = err.Error()
	}
	res.Model = cmp.Or(res.Model, req.Slug)

	if req.ModelID != nil {
		if recErr := r.models.RecordVerification(ctx, budgetID, *req.ModelID, res.Error); recErr != nil {
			logger.Logger(ctx).Warn("recording AI model test", "error", recErr)
		}
	}
	return res, nil
}

// ListModels returns the chat models the owner's key for provider can run.
func (r *Resolver) ListModels(ctx context.Context, provider model.LLMProviderName) ([]model.ListedLLMModel, error) {
	budgetID, err := utils.BudgetIDFromContext(ctx)
	if err != nil {
		return nil, err
	}
	key, err := r.keys.GetForBudget(ctx, budgetID, provider)
	if err != nil {
		return nil, err
	}
	return r.clients.ListModels(ctx, *key)
}

// keyModel is the model req names, run on the saved key, for building a client
// before the model is saved.
func keyModel(key *model.UserLLMProvider, req model.TestUserLLMModelRequest) model.UserLLMModel {
	return model.UserLLMModel{
		ProviderID:      key.ID,
		Provider:        key.Provider,
		Kind:            req.Kind,
		Slug:            req.Slug,
		Endpoint:        req.Endpoint,
		APIKeyEncrypted: key.APIKeyEncrypted,
		BaseURL:         key.BaseURL,
		KeyUpdatedAt:    key.UpdatedAt,
	}
}

func (r *Resolver) testChat(ctx context.Context, m model.UserLLMModel) (string, error) {
	client, err := r.clients.ResolveLLM(m)
	if err != nil {
		return "", err
	}
	chatRes, err := client.Chat(ctx, model.ChatRequest{
		Provider:  string(m.Provider),
		Model:     m.Slug,
		MaxTokens: 64,
		Messages:  []model.AgentMessage{llm.TextMessage(model.RoleUser, "Reply with the single word: ok")},
	}, nil)
	if err != nil {
		return "", err
	}
	if chatRes != nil {
		return chatRes.Model, nil
	}
	return "", nil
}

func (r *Resolver) testDecision(ctx context.Context, m model.UserLLMModel) (string, error) {
	if m.Endpoint == "" {
		return "", fmt.Errorf("a decision model needs an endpoint")
	}
	client, err := r.clients.ResolveDecisions(m)
	if err != nil {
		return "", err
	}
	return decisions.Probe(ctx, client, m.Slug)
}

// testEmbedding checks the model answers, with vectors of the size stored ones
// have.
func (r *Resolver) testEmbedding(ctx context.Context, m model.UserLLMModel) (string, error) {
	embedder, err := r.clients.ResolveEmbedder(m)
	if err != nil {
		return "", err
	}
	if _, err := embedder.Embed(ctx, m.Slug, "Rs. 100 debited at a cafe"); err != nil {
		return "", err
	}
	return m.Slug, nil
}
