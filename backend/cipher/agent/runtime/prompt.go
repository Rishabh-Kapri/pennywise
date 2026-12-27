package agent

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"

	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

// SystemPrompt is split so the bulk of the instructions can be cached. Static
// must be byte-identical across requests; Dynamic holds everything that varies
// (date, learned preferences, budget id) and is placed after it.
type SystemPrompt struct {
	Static  string
	Dynamic string
	Args    []any
}

// message is the system message for the prompt. The static half carries the
// cache breakpoint; the dynamic half follows it so a new day or an updated
// memory document does not invalidate the prefix.
func (p SystemPrompt) message() (sharedModel.AgentMessage, bool) {
	blocks := make([]sharedModel.ContentBlock, 0, 2)
	if p.Static != "" {
		blocks = append(blocks, sharedModel.ContentBlock{Type: "text", Text: p.Static, Cacheable: true})
	}
	if p.Dynamic != "" {
		blocks = append(blocks, sharedModel.ContentBlock{Type: "text", Text: fmt.Sprintf(p.Dynamic, p.Args...)})
	}
	return sharedModel.AgentMessage{Role: sharedModel.RoleSystem, Content: blocks}, len(blocks) > 0
}

// promptVersionLength is how many hex characters of the hash are kept.
const promptVersionLength = 12

// PromptVersion identifies the prompt a run is made with: a hash of the
// system prompt (the static part and the dynamic template, before its values
// are filled in) and the tool definitions. Any edit to either gives a new
// version, so runs and evals can be compared per version.
func PromptVersion(prompt SystemPrompt, tools []sharedModel.ToolDefiniton) string {
	h := sha256.New()
	h.Write([]byte(prompt.Static))
	h.Write([]byte{0})
	h.Write([]byte(prompt.Dynamic))
	h.Write([]byte{0})
	// Struct fields marshal in order and map keys sorted, so this is stable.
	if encoded, err := json.Marshal(tools); err == nil {
		h.Write(encoded)
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil))[:promptVersionLength]
}
