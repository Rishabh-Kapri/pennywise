package model

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// Accumulated result of a single llm call
type StepResult struct {
	Text       string
	Reasoning  string
	ToolCalls  []ToolCall
	Usage      Usage
	MaxTokens  int
	Model      string
	Err        error
	StopReason StopReason
}

type AgentEvent string

const (
	AgentEventChatSubscribe AgentEvent = "pennywise::agent::chat::subscribe"
	AgentEventChatStream    AgentEvent = "pennywise::agent::chat::stream"
)

// AgentEventsRedisStream is the Redis stream cipher writes chat events to and
// go-pennywise-api reads them from for its websockets.
const AgentEventsRedisStream = "pubsub"

// Agent keys (agent_key enum): who an agent run belongs to.
const (
	AgentKeyChat = "chat"
	// AgentKeyPipeline is a pipeline job that calls models (message steps,
	// statement reading): one run per job, its id on jobs.agent_run_id.
	AgentKeyPipeline = "pipeline"
)

type AgentRunStatus string

const (
	AgentRunStatusQueued    AgentRunStatus = "QUEUED"
	AgentRunStatusRunning   AgentRunStatus = "RUNNING"
	AgentRunStatusCompleted AgentRunStatus = "COMPLETED"
	AgentRunStatusFailed    AgentRunStatus = "FAILED"
	AgentRunStatusCancelled AgentRunStatus = "CANCELLED"
)

type Role string

const (
	RoleSystem    Role = "system"
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
	RoleTool      Role = "tool"
)

type MessageType string

const (
	MessageTypeText      MessageType = "text"
	MessageTypeReasoning MessageType = "reasoning"
	MessageTypeToolCall  MessageType = "tool_call"
	// MessageTypeNote is Pennywise's own remark under an answer. The model
	// never sees it.
	MessageTypeNote MessageType = "note"
)

type AgentConversation struct {
	ID       uuid.UUID      `json:"id"`
	AgentKey string         `json:"agentKey"`
	UserID   uuid.UUID      `json:"userId"`
	BudgetID uuid.UUID      `json:"budgetId"`
	Title    *string        `json:"title,omitempty"`
	Metadata map[string]any `json:"metadata,omitempty"`
	// Usage totals the model calls of the conversation's runs. Only the
	// conversation list fills it.
	Usage     *ModelUsage `json:"usage,omitempty"`
	CreatedAt time.Time   `json:"createdAt"`
	UpdatedAt time.Time   `json:"updatedAt"`
}

type MessagePart struct {
	Type        MessageType     `json:"type"`
	Content     *string         `json:"content,omitempty"`
	ID          *string         `json:"id,omitempty"`
	Name        *string         `json:"name,omitempty"`
	DisplayName *string         `json:"displayName,omitempty"` // display name of the tool
	Summary     *string         `json:"summary,omitempty"`     // summary of the tool
	Result      json.RawMessage `json:"result,omitempty"`      // normalized result of the tool
}

type ConversationMessage struct {
	ID             uuid.UUID       `json:"id"`
	ConversationID uuid.UUID       `json:"conversationId"`
	RunID          *uuid.UUID      `json:"runId,omitempty"`
	Role           Role            `json:"role"`
	Sequence       int             `json:"sequence"`
	Content        json.RawMessage `json:"content"` // content parts of the convo
	Metadata       map[string]any  `json:"metadata,omitempty"`
	CreatedAt      time.Time       `json:"createdAt"`
	UpdatedAt      time.Time       `json:"updatedAt"`
}

type AgentRunCreateRequest struct {
	Message              string                `json:"message"`
	PrevMessages         []ConversationMessage `json:"prevMessages,omitempty"`
	PrevRuns             []AgentRun            `json:"prevRuns,omitempty"`
	BudgetID             *uuid.UUID            `json:"budgetId,omitempty"`
	RunID                *uuid.UUID            `json:"runId,omitempty"`
	AgentKey             *string               `json:"agentKey,omitempty"`
	ConversationID       *uuid.UUID            `json:"conversationId,omitempty"`
	MessageID            *uuid.UUID            `json:"messageId,omitempty"`
	Title                *string               `json:"title,omitempty"`
	ModelProvider        *string               `json:"modelProvider,omitempty"`
	ModelName            *string               `json:"modelName,omitempty"`
	Temperature          *float64              `json:"temperature,omitempty"`
	MaxTokens            *int                  `json:"maxTokens,omitempty"`
	Stream               bool                  `json:"stream,omitempty"`
	ConversationMetadata map[string]any        `json:"conversationMetadata,omitempty"`
	MessageMetadata      map[string]any        `json:"messageMetadata,omitempty"`
	Metadata             map[string]any        `json:"metadata,omitempty"`
}

type AgentRun struct {
	ID             uuid.UUID             `json:"id"`
	AgentKey       string                `json:"agentKey"`
	UserID         *uuid.UUID            `json:"userId,omitempty"`
	BudgetID       *uuid.UUID            `json:"budgetId,omitempty"`
	ConversationID *uuid.UUID            `json:"conversationId,omitempty"`
	Status         AgentRunStatus        `json:"status"`
	ModelProvider  *string               `json:"modelProvider,omitempty"`
	ModelName      *string               `json:"modelName,omitempty"`
	Temperature    *float64              `json:"temperature,omitempty"`
	MaxTokens      *int                  `json:"maxTokens,omitempty"`
	UserMessage    string                `json:"userMessage,omitempty"`
	FinalMessage   *string               `json:"finalMessage,omitempty"`
	Error          *string               `json:"error,omitempty"`
	TraceID        *string               `json:"traceId,omitempty"`
	StartedAt      *time.Time            `json:"startedAt,omitempty"`
	CompletedAt    *time.Time            `json:"completedAt,omitempty"`
	CreatedAt      *time.Time            `json:"createdAt,omitempty"`
	UpdatedAt      *time.Time            `json:"updatedAt,omitempty"`
	Metadata       map[string]any        `json:"metadata,omitempty"`
	Conversation   *AgentConversation    `json:"conversation,omitempty"`
	Messages       []ConversationMessage `json:"messages,omitempty"`

	// Metrics, filled when the run finishes; nil on runs from before they
	// were columns (those keep their counts in Metadata). Rolled up from the
	// run's llm_usage rows.
	StopReason       *string `json:"stopReason,omitempty"`
	InputTokens      *int    `json:"inputTokens,omitempty"`
	OutputTokens     *int    `json:"outputTokens,omitempty"`
	CacheReadTokens  *int    `json:"cacheReadTokens,omitempty"`
	CacheWriteTokens *int    `json:"cacheWriteTokens,omitempty"`
	CostMicros       *int64  `json:"costMicros,omitempty"`
	PromptVersion    *string `json:"promptVersion,omitempty"`
	ResolvedProvider *string `json:"resolvedProvider,omitempty"`
	ResolvedModel    *string `json:"resolvedModel,omitempty"`
	TurnCount        *int    `json:"turnCount,omitempty"`
	ToolCallCount    *int    `json:"toolCallCount,omitempty"`
	// ToolInvocations is filled only where a caller needs them (replaying a
	// conversation's earlier runs).
	ToolInvocations []ToolInvocation `json:"toolInvocations,omitempty"`
}

// AgentModel is a model the assistant can answer with (GET /api/agent/models).
type AgentModel struct {
	Provider  LLMProviderName `json:"provider"`
	Name      string          `json:"name"`
	IsDefault bool            `json:"isDefault"`
}
