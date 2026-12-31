package otelSDK

// AI instrumentation scopes are also the Langfuse export allowlist.
const (
	AgentScope = "pennywise/agent"
	LLMScope   = "pennywise/llm"
)

const (
	// JobObservation is the observation type of a background job's span.
	JobObservation = "chain"
	// ModelCallsKey counts the model calls inside a job's span. A job that made
	// none has nothing to show in Langfuse.
	ModelCallsKey = "langfuse.trace.metadata.model_calls"
)
