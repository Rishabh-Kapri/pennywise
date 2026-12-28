package llm

import sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"

// SkipThinking is for a short side task, such as a title, on whichever model the
// chat uses. A local thinking model would spend the whole reply on its reasoning
// and leave nothing. Only Ollama takes this for every model: OpenAI's older ones
// refuse a reasoning setting.
func SkipThinking(req *sharedModel.ChatRequest) {
	if req.Provider == string(sharedModel.LLMProviderOllama) {
		req.ReasoningEffort = "low"
	}
}
