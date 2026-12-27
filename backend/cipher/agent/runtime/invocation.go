package agent

import (
	"bytes"
	"encoding/json"
	"time"
	"unicode/utf8"

	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

// toolPayloadLimit bounds a tool invocation's stored input and output. Most
// results are a few KB; a larger one (a wide SQL result) keeps a preview.
const toolPayloadLimit = 32 << 10

// toolPayloadPreview is how much of an oversized payload is kept.
const toolPayloadPreview = 16 << 10

// newToolInvocation builds the row for one tool call, bounding what's stored.
func newToolInvocation(
	sequence int,
	turn int,
	call sharedModel.ToolCall,
	isError bool,
	resultJSON []byte,
	duration time.Duration,
) sharedModel.ToolInvocation {
	input := call.Arguments
	if len(bytes.TrimSpace(input)) == 0 {
		input = json.RawMessage(`{}`)
	}
	storedInput, inputBytes, inputCut := boundToolJSON(input)
	storedOutput, outputBytes, outputCut := boundToolJSON(resultJSON)
	durationMs := int(duration.Milliseconds())
	return sharedModel.ToolInvocation{
		Sequence:    sequence,
		Turn:        max(turn, 1),
		ToolCallID:  call.ID,
		ToolName:    call.Name,
		Input:       storedInput,
		Output:      storedOutput,
		IsError:     isError,
		InputBytes:  inputBytes,
		OutputBytes: outputBytes,
		Truncated:   inputCut || outputCut,
		DurationMs:  &durationMs,
	}
}

// truncatedPayload is what an oversized input or output is stored as.
type truncatedPayload struct {
	Truncated bool   `json:"truncated"`
	Bytes     int    `json:"bytes"`
	Preview   string `json:"preview"`
}

// boundToolJSON returns raw as JSON Postgres will store, cut to
// toolPayloadLimit, with its original size. Text that isn't valid JSON (a
// model's malformed arguments) is stored as a JSON string.
func boundToolJSON(raw []byte) (json.RawMessage, int, bool) {
	size := len(raw)
	if !json.Valid(raw) {
		encoded, err := json.Marshal(string(raw))
		if err != nil {
			encoded = []byte(`""`)
		}
		raw = encoded
	}
	// jsonb refuses the NUL character.
	raw = bytes.ReplaceAll(raw, []byte(`\u0000`), []byte(`�`))
	if len(raw) <= toolPayloadLimit {
		return json.RawMessage(raw), size, false
	}
	preview := raw[:toolPayloadPreview]
	for len(preview) > 0 && !utf8.Valid(preview) {
		preview = preview[:len(preview)-1]
	}
	encoded, err := json.Marshal(truncatedPayload{Truncated: true, Bytes: size, Preview: string(preview)})
	if err != nil {
		return json.RawMessage(`{"truncated":true}`), size, true
	}
	return json.RawMessage(encoded), size, true
}

// TruncatedPreview reports whether a stored payload was cut, and the part kept.
func TruncatedPreview(stored json.RawMessage) (string, bool) {
	var payload truncatedPayload
	if err := json.Unmarshal(stored, &payload); err != nil || !payload.Truncated {
		return "", false
	}
	return payload.Preview, true
}
