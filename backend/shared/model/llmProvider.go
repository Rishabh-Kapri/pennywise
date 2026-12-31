package model

import (
	"time"

	"github.com/google/uuid"
)

// LLMProviderName is the llm_provider enum: the providers a user can bring.
type LLMProviderName string

const (
	LLMProviderOpenAI     LLMProviderName = "openai"
	LLMProviderAnthropic  LLMProviderName = "anthropic"
	LLMProviderOpenRouter LLMProviderName = "openrouter"
	LLMProviderOllama     LLMProviderName = "ollama"
	// LLMProviderLumo is a user's own lumo-tamer server, which fronts Proton's
	// Lumo with a Responses API. Chat models only.
	LLMProviderLumo LLMProviderName = "lumo"
	// LLMProviderTypeSafe runs Jev. It has no chat API, only decisions.
	LLMProviderTypeSafe LLMProviderName = "typesafe"
)

// Valid reports whether p is a provider users may configure.
func (p LLMProviderName) Valid() bool {
	switch p {
	case LLMProviderOpenAI, LLMProviderAnthropic, LLMProviderOpenRouter, LLMProviderOllama, LLMProviderLumo, LLMProviderTypeSafe:
		return true
	}
	return false
}

// UserLLMProvider is a saved key: a user_llm_providers row as the API returns
// it. The key itself never leaves the server; HasAPIKey and APIKeyHint
// describe it. Models used with the key are UserLLMModel rows.
type UserLLMProvider struct {
	ID         uuid.UUID       `json:"id"`
	UserID     uuid.UUID       `json:"userId"`
	Provider   LLMProviderName `json:"provider"`
	HasAPIKey  bool            `json:"hasApiKey"`
	APIKeyHint string          `json:"apiKeyHint,omitempty"`
	BaseURL    string          `json:"baseUrl,omitempty"`
	Enabled    bool            `json:"enabled"`
	// Privacy is what every model on the key may be sent, by task, unless the
	// model has a rule of its own.
	Privacy   LLMPrivacy `json:"privacy"`
	CreatedAt time.Time  `json:"createdAt"`
	UpdatedAt time.Time  `json:"updatedAt"`
	// APIKeyEncrypted is only filled for cipher, which decrypts it.
	APIKeyEncrypted []byte `json:"-"`
}

// UpsertUserLLMProviderRequest is PUT /api/ai-providers/:provider. An omitted
// APIKey keeps the saved one; an empty string clears it (Ollama only).
type UpsertUserLLMProviderRequest struct {
	APIKey  *string `json:"apiKey"`
	BaseURL string  `json:"baseUrl"`
	Enabled *bool   `json:"enabled"`
}

// LLMModelKind is the llm_model_kind enum.
type LLMModelKind string

const (
	// LLMModelChat is a conversational LLM: extraction, prediction, the assistant.
	LLMModelChat LLMModelKind = "chat"
	// LLMModelDecision is a small classification model called through the
	// decisions API at a user-given endpoint.
	LLMModelDecision LLMModelKind = "decision"
	// LLMModelEmbedding turns text into the vectors semantic search compares.
	// One default per user; every stored vector must come from the same model.
	LLMModelEmbedding LLMModelKind = "embedding"
)

func (k LLMModelKind) Valid() bool {
	return k == LLMModelChat || k == LLMModelDecision || k == LLMModelEmbedding
}

// SelfHosted reports whether the provider is the user's own server: its key
// carries a base URL and the API key is optional.
func (p LLMProviderName) SelfHosted() bool {
	return p == LLMProviderOllama || p == LLMProviderLumo
}

// ServesChat reports whether Pennywise can run chat models with this provider's keys.
func (p LLMProviderName) ServesChat() bool {
	return p != LLMProviderTypeSafe
}

// ServesEmbeddings reports whether Pennywise can embed with this provider's keys.
func (p LLMProviderName) ServesEmbeddings() bool {
	return p == LLMProviderOllama || p == LLMProviderOpenRouter
}

// UserLLMModel is a model the user runs with one of their keys
// (user_llm_models).
type UserLLMModel struct {
	ID         uuid.UUID       `json:"id"`
	UserID     uuid.UUID       `json:"userId"`
	ProviderID uuid.UUID       `json:"providerId"`
	Provider   LLMProviderName `json:"provider"`
	Kind       LLMModelKind    `json:"kind"`
	Slug       string          `json:"slug"`
	// Endpoint is the decisions API to call. Decision models only.
	Endpoint  string `json:"endpoint,omitempty"`
	IsDefault bool   `json:"isDefault"`
	// Enabled: a disabled model is kept but never run.
	Enabled bool `json:"enabled"`
	// Priority orders the models of a kind, after the default. Lower runs first.
	Priority       int        `json:"priority"`
	LastVerifiedAt *time.Time `json:"lastVerifiedAt,omitempty"`
	LastError      string     `json:"lastError,omitempty"`
	LLMModelPricing
	LLMModelLimits
	// Privacy is what the model may be sent, by task: its own rules over its
	// key's.
	Privacy LLMPrivacy `json:"privacy"`
	// ShownAll lets a cloud model see what one on the owner's own server would,
	// past its privacy settings. It is never stored: the owner picks the model
	// and says so for one run of Try it out.
	ShownAll  bool      `json:"-" db:"-"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`

	// The key's settings, only filled for cipher, which calls the model.
	APIKeyEncrypted []byte    `json:"-"`
	BaseURL         string    `json:"-"`
	KeyUpdatedAt    time.Time `json:"-"`
}

// CreateUserLLMModelRequest is POST /api/ai-models. The model is tested before
// it's saved. The first model of a kind becomes its default.
type CreateUserLLMModelRequest struct {
	Provider    LLMProviderName `json:"provider"`
	Kind        LLMModelKind    `json:"kind"`
	Slug        string          `json:"slug"`
	Endpoint    string          `json:"endpoint"`
	MakeDefault bool            `json:"makeDefault"`
}

// UpdateUserLLMModelRequest is PUT /api/ai-models/:id. The model is tested
// again before the change is saved.
type UpdateUserLLMModelRequest struct {
	Slug     string `json:"slug"`
	Endpoint string `json:"endpoint"`
}

// LLMModelPricing is what the user says a model costs, for providers that
// don't report a cost (TypeSafe, Lumo; OpenAI and Anthropic send tokens but no
// price). Millionths of a US dollar; nil means no price. A call costs
// PerCall (successful calls only) plus its tokens at the per-million rates:
// the database's llm_call_cost_micros does the sum.
type LLMModelPricing struct {
	PricePerCallMicros       *int64 `json:"pricePerCallMicros,omitempty"`
	PriceInputPerMTokMicros  *int64 `json:"priceInputPerMTokMicros,omitempty"`
	PriceOutputPerMTokMicros *int64 `json:"priceOutputPerMTokMicros,omitempty"`
}

// Valid reports that no price is negative.
func (p LLMModelPricing) Valid() bool {
	for _, v := range []*int64{p.PricePerCallMicros, p.PriceInputPerMTokMicros, p.PriceOutputPerMTokMicros} {
		if v != nil && *v < 0 {
			return false
		}
	}
	return true
}

// Bounds of LLMModelLimits. A context smaller than the least can't hold a chat
// and the assistant's tools.
const (
	MinContextWindow = 8192
	MaxModelTokens   = 2_000_000
)

// LLMModelLimits are the owner's token limits on a model. Nil is no limit.
type LLMModelLimits struct {
	// MaxOutputTokens ends a chat reply, its reasoning included. Steps that read
	// messages, statements and receipts have limits of their own.
	MaxOutputTokens *int `json:"maxOutputTokens,omitempty"`
	// ContextWindow is how much an Ollama model reads and writes at once
	// (num_ctx). More needs more memory on the server.
	ContextWindow *int `json:"contextWindow,omitempty"`
}

// Valid reports that each limit is one a model can work with.
func (l LLMModelLimits) Valid() bool {
	return (l.MaxOutputTokens == nil || *l.MaxOutputTokens > 0 && *l.MaxOutputTokens <= MaxModelTokens) &&
		(l.ContextWindow == nil || *l.ContextWindow >= MinContextWindow && *l.ContextWindow <= MaxModelTokens)
}

// SetUserLLMModelLimitsRequest is PUT /api/ai-models/:id/limits. An omitted
// limit is removed.
type SetUserLLMModelLimitsRequest = LLMModelLimits

// ListedLLMModel is a chat model a provider offers, from its own list. A nil
// field is something the provider doesn't say.
type ListedLLMModel struct {
	Slug string `json:"slug"`
	Name string `json:"name,omitempty"`
	// Tools: the assistant only works with a model that can call tools.
	Tools  *bool `json:"tools,omitempty"`
	Images *bool `json:"images,omitempty"`
	// ChatOnly: no host of the model promises to keep nothing, and Pennywise
	// sends messages and receipts only to one that does.
	ChatOnly      bool `json:"chatOnly,omitempty"`
	ContextTokens int  `json:"contextTokens,omitempty"`
	LLMModelPricing
}

// AddListedModelsRequest is POST /api/ai-models/listed: chat models picked from
// the provider's list. They aren't tested, as the provider says they exist.
type AddListedModelsRequest struct {
	Provider LLMProviderName `json:"provider"`
	Slugs    []string        `json:"slugs"`
}

// SetUserLLMModelPricingRequest is PUT /api/ai-models/:id/pricing. Every field
// is replaced: an omitted one clears that price. The model's past calls that
// had no provider cost are repriced with it.
type SetUserLLMModelPricingRequest = LLMModelPricing

// SetUserLLMModelEnabledRequest is PUT /api/ai-models/:id/enabled.
type SetUserLLMModelEnabledRequest struct {
	Enabled *bool `json:"enabled" binding:"required"`
}

// ReorderUserLLMModelsRequest is PUT /api/ai-models/order: every model of the
// kind, in the order they should run.
type ReorderUserLLMModelsRequest struct {
	Kind LLMModelKind `json:"kind"`
	IDs  []uuid.UUID  `json:"ids"`
}

// TestUserLLMModelRequest is what cipher tests: a saved model (ModelID set,
// and the result is recorded on it) or one about to be saved.
type TestUserLLMModelRequest struct {
	ModelID  *uuid.UUID      `json:"modelId,omitempty"`
	Provider LLMProviderName `json:"provider"`
	Kind     LLMModelKind    `json:"kind"`
	Slug     string          `json:"slug"`
	Endpoint string          `json:"endpoint,omitempty"`
}

// TestUserLLMModelResponse is the result of a tiny test call.
type TestUserLLMModelResponse struct {
	OK        bool   `json:"ok"`
	Model     string `json:"model,omitempty"`
	Error     string `json:"error,omitempty"`
	LatencyMs int64  `json:"latencyMs"`
}
