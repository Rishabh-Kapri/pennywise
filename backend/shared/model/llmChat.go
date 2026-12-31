package model

import (
	"encoding/json"
	"time"
)

type StopReason string

const (
	StopReasonEndTurn   StopReason = "end_turn"
	StopReasonToolUse   StopReason = "tool_use"
	StopReasonMaxTokens StopReason = "max_tokens"
	StopReasonError     StopReason = "error"
	// StopReasonRepeating is ours: the model wrote the same thing over and over,
	// so its answer was cut off.
	StopReasonRepeating StopReason = "repeating"
)

type ChatType string

const (
	ChatBotChatType      ChatType = "CHAT_BOT"
	EmailPredictChatType ChatType = "EMAIL_PREDICT"
	MemoryChatType       ChatType = "MEMORY"
)

type Usage struct {
	// Available reports whether the provider supplied usage, including valid zero counts.
	Available bool
	// InputTokens is every prompt token, cached or not (providers that count
	// cached tokens apart, like Anthropic, add them back).
	InputTokens  int
	OutputTokens int
	TotalTokens  int
	// CacheReadTokens and CacheWriteTokens report prompt-cache activity where the
	// provider exposes it. A CacheReadTokens that stays at zero across repeated
	// turns means something volatile has crept into the prompt prefix.
	CacheReadTokens  int
	CacheWriteTokens int
	// Cost is what the provider says the call cost, in US dollars; nil when
	// it doesn't say.
	Cost *float64
}

type ContentBlock struct {
	Type string
	Text string
	// Cacheable marks this block as the end of a stable prompt prefix. It is a
	// provider-neutral hint: adapters that support explicit prompt caching place
	// a breakpoint here, and the rest ignore it. Everything after the last
	// Cacheable block is treated as volatile, so never set it on a block whose
	// text varies between requests.
	Cacheable bool
}

type AgentMessage struct {
	Sequence int
	Role     Role
	Content  []ContentBlock
	Images   []string
	// CreatedAt is when the message actually happened, carried over from
	// ConversationMessage on replay. The memory observer records a timestamp per
	// observation and has no other source for it — left zero it invents one.
	// Zero means "produced during the current run", i.e. now.
	CreatedAt  time.Time
	ToolCalls  []ToolCall
	ToolResult *ToolResult
	Name       string
	// Reasoning is what the model thought before the tool calls of this run.
	Reasoning string
}

type ChatRequest struct {
	Provider    string
	Model       string
	Messages    []AgentMessage
	Tools       []ToolDefiniton
	ToolChoice  []ToolChoice
	Temperature float32
	MaxTokens   int
	// ContextWindow is how many tokens the prompt and answer may use
	// together. 0 keeps the provider's default. Only Ollama honours it
	// (num_ctx); its default (4096) is too small once a page image is in
	// the prompt.
	ContextWindow int
	Metadata      map[string]string
	Stream        bool
	Format        any // "json" forces JSON output; a JSON-schema map constrains the output shape via structured outputs (Ollama only for now)
	ChatType      ChatType
	// ReasoningEffort ("low", "medium", "high") caps how long a reasoning
	// model thinks before answering. Empty keeps the provider's default.
	// Honoured by the Responses-API providers (OpenRouter, OpenAI, Lumo);
	// Ollama turns thinking off for "low", and for any request with a Format;
	// mechanical steps such as transcribing a statement set it low, since
	// the thinking otherwise eats the output budget the answer needs.
	ReasoningEffort string
	// NoRetention asks for a provider that keeps nothing of the request and
	// doesn't train on it. Only OpenRouter chooses between providers.
	NoRetention bool
}

type ChatResponse struct {
	ID          string
	Model       string
	Message     AgentMessage
	Reasoning   string
	Usage       Usage
	StopReason  StopReason
	RawProvider any // this is the raw message from the llm provider
}

type ToolDefiniton struct {
	Name        string
	Description string
	InputSchema ToolSchema
}

type ToolSchema struct {
	Type                 string                `json:"type"`
	Items                *ToolSchema           `json:"items,omitempty"`
	Enum                 *[]any                `json:"enum,omitempty"`
	Properties           map[string]ToolSchema `json:"properties,omitempty"`
	Required             []string              `json:"required,omitempty"`
	Description          string                `json:"description,omitempty"`
	AdditionalProperties bool                  `json:"additionalProperties,omitempty"`
}

type ToolCall struct {
	ID        string
	Name      string
	Arguments json.RawMessage
}

type ToolResult struct {
	ToolCallId string
	Name       string
	Content    []ContentBlock
	IsError    bool
}

type ToolResultNormalized struct {
	DisplayName string
	Summary     string
	Result      json.RawMessage
}

type ToolChoice struct {
	Type string
	Name string
}

const (
	ToolChoiceAuto     = "auto"
	ToolChoiceNone     = "none"
	ToolChoiceRequired = "required"
	ToolChoiceSpecific = "specific"
)

type ChunkEvent string

const (
	ChunkEventStarted       ChunkEvent = "started"
	ChunkEventText          ChunkEvent = "text"
	ChunkEventReasoning     ChunkEvent = "reasoning"
	ChunkEventMessage       ChunkEvent = "message"
	ChunkEventToolCallStart ChunkEvent = "tool_call_start"
	ChunkEventToolCall      ChunkEvent = "tool_call"
	ChunkEventToolCallDelta ChunkEvent = "tool_call_delta"
	ChunkEventToolResult    ChunkEvent = "tool_result"
	ChunkEventCompleted     ChunkEvent = "completed"
	ChunkEventError         ChunkEvent = "error"
)

type StreamChunk struct {
	Type ChunkEvent
	Text string // Text Content (for ChunkEvent)

	// Tool call fields (for ChunkEventToolCallDelta, ChunkEventToolCall, ChunkEventToolCallStart)
	ToolCallID    string
	ToolName      string
	ToolArgsDelta string

	OutputIndex int

	Usage      Usage
	StopReason StopReason
	Model      string
}
