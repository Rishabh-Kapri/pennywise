package model

import "strings"

// LLMPrivacyTask is a kind of work a model does for Pennywise. Each has its own
// rule for what the model may be sent.
type LLMPrivacyTask string

const (
	// LLMPrivacyAssistant is the chat, its titles and its memory.
	LLMPrivacyAssistant LLMPrivacyTask = "assistant"
	// LLMPrivacyMessages is checking and reading bank emails and texts.
	LLMPrivacyMessages LLMPrivacyTask = "messages"
	// LLMPrivacyCategories is picking payees and categories.
	LLMPrivacyCategories LLMPrivacyTask = "categories"
	// LLMPrivacyStatements is reading statements.
	LLMPrivacyStatements LLMPrivacyTask = "statements"
	// LLMPrivacyReceipts is reading receipts and placing their items. Nothing
	// in a picture can be masked, so it's off for a cloud model until its
	// owner allows it: ask [UserLLMModel.PrivacyRule], not [LLMPrivacy.Rule].
	LLMPrivacyReceipts LLMPrivacyTask = "receipts"
)

// LLMPrivacyTasks lists every task.
var LLMPrivacyTasks = []LLMPrivacyTask{
	LLMPrivacyAssistant, LLMPrivacyMessages, LLMPrivacyCategories, LLMPrivacyStatements, LLMPrivacyReceipts,
}

// LLMPrivacyMode is how much financial detail a model may be sent.
type LLMPrivacyMode string

const (
	// LLMPrivacyExact sends exact amounts. The default.
	LLMPrivacyExact LLMPrivacyMode = "exact"
	// LLMPrivacyAggregates sends totals, never single transactions.
	LLMPrivacyAggregates LLMPrivacyMode = "aggregates"
	// LLMPrivacyNoAmounts sends no amounts.
	LLMPrivacyNoAmounts LLMPrivacyMode = "no_amounts"
	// LLMPrivacyOff keeps the model away from the task.
	LLMPrivacyOff LLMPrivacyMode = "off"
)

// LLMPrivacyRule is what a model may be sent for one task. Account numbers,
// contact details and credentials are masked whatever it says.
type LLMPrivacyRule struct {
	Mode LLMPrivacyMode `json:"mode"`
	// Notes sends the notes on transactions. Assistant only.
	Notes bool `json:"notes,omitempty"`
}

// LLMPrivacy is a model's rules. A task that isn't listed uses the default.
type LLMPrivacy map[LLMPrivacyTask]LLMPrivacyRule

// llmPrivacyModes lists the modes each task can work with: a model can't read
// an amount off a bank email it isn't shown.
var llmPrivacyModes = map[LLMPrivacyTask][]LLMPrivacyMode{
	LLMPrivacyAssistant:  {LLMPrivacyExact, LLMPrivacyAggregates, LLMPrivacyNoAmounts, LLMPrivacyOff},
	LLMPrivacyMessages:   {LLMPrivacyExact, LLMPrivacyOff},
	LLMPrivacyCategories: {LLMPrivacyExact, LLMPrivacyNoAmounts, LLMPrivacyOff},
	LLMPrivacyStatements: {LLMPrivacyExact, LLMPrivacyOff},
	LLMPrivacyReceipts:   {LLMPrivacyExact, LLMPrivacyOff},
}

// Valid reports that every task is known and its mode is one it can work with.
func (p LLMPrivacy) Valid() bool {
	for task, rule := range p {
		ok := false
		for _, mode := range llmPrivacyModes[task] {
			ok = ok || mode == rule.Mode
		}
		if !ok || (rule.Notes && task != LLMPrivacyAssistant) {
			return false
		}
	}
	return true
}

// Rule returns the rule for a task.
func (p LLMPrivacy) Rule(task LLMPrivacyTask) LLMPrivacyRule {
	if rule, ok := p[task]; ok && rule.Mode != "" {
		return rule
	}
	return LLMPrivacyRule{Mode: LLMPrivacyExact}
}

// Local reports whether the model runs on the owner's own server. Ollama also
// passes calls on to its cloud, for models named "...cloud".
func (m UserLLMModel) Local() bool {
	return m.Provider == LLMProviderOllama && !strings.HasSuffix(m.Slug, "cloud") && !strings.Contains(m.BaseURL, "ollama.com")
}

// PrivacyRule returns the model's rule for a task, with the default that suits
// where the model runs.
func (m UserLLMModel) PrivacyRule(task LLMPrivacyTask) LLMPrivacyRule {
	if _, set := m.Privacy[task]; !set && task == LLMPrivacyReceipts && !m.Local() {
		return LLMPrivacyRule{Mode: LLMPrivacyOff}
	}
	return m.Privacy.Rule(task)
}

// PrivacyTask is the task a call's purpose belongs to. An unlabelled call is
// held to the assistant's rule.
func (p LLMUsagePurpose) PrivacyTask() LLMPrivacyTask {
	switch purpose := string(p); {
	case p == LLMPurposeCategoryDescribe, p == LLMPurposePipelinePredict, strings.HasPrefix(purpose, "predict_"):
		return LLMPrivacyCategories
	case strings.HasPrefix(purpose, "statement_"):
		return LLMPrivacyStatements
	case strings.HasPrefix(purpose, "receipt_"):
		return LLMPrivacyReceipts
	case p == LLMPurposeDecision, strings.HasPrefix(purpose, "pipeline_"), strings.HasPrefix(purpose, "parse_"):
		return LLMPrivacyMessages
	}
	return LLMPrivacyAssistant
}

// SetUserLLMModelPrivacyRequest is PUT /api/ai-models/:id/privacy. It replaces
// every rule.
type SetUserLLMModelPrivacyRequest struct {
	Privacy LLMPrivacy `json:"privacy" binding:"required"`
}
