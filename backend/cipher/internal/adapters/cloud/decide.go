package cloud

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/privacy"
)

// Decider weighs a payment without seeing names or places. Its caller writes
// the prompt from what Hide gave it, so the call counts as rebuilt.
type Decider struct{ Next ports.Decider }

func (d Decider) AskJSON(ctx context.Context, system, user string, schema json.RawMessage) (string, error) {
	return d.Next.AskJSON(privacy.WithRebuilt(ctx), system+"\n\n"+strings.TrimSpace(blankNote)+" The same blank always stands for the same words.", user, schema)
}

// The texts are rebuilt together, so that the same words get the same blank.
// between is made of words the allow list keeps.
const between = "per per per"

var betweenRe = regexp.MustCompile(`\s*` + between + `\s*`)

func (d Decider) Hide(texts []string) ([]string, func(string) string) {
	if len(texts) == 0 {
		return texts, func(answer string) string { return answer }
	}
	r := rebuild(between + "\n" + strings.Join(texts, "\n"+between+"\n") + "\n" + between)
	shown := betweenRe.Split(r.text, -1)
	if len(shown) != len(texts)+2 {
		// A text that reads like the separator: better nothing than a mix-up.
		return make([]string, len(texts)), func(string) string { return "" }
	}
	return shown[1 : len(texts)+1], func(answer string) string {
		return blankRe.ReplaceAllStringFunc(answer, func(b string) string { return r.values[b] })
	}
}

func (Decider) CategoryText(text string) string { return privacy.SafeCategory(text) }

// ForMadeUp shows a cloud model everything. It is only for the cases in this
// repository, which nobody lived: never use it for a real payment.
func (d Decider) ForMadeUp() ports.Decider { return madeUp{d} }

type madeUp struct{ Decider }

func (m madeUp) AskJSON(ctx context.Context, system, user string, schema json.RawMessage) (string, error) {
	return m.Next.AskJSON(privacy.WithRebuilt(ctx), system, user, schema)
}

func (madeUp) Hide(texts []string) ([]string, func(string) string) {
	return texts, func(answer string) string { return answer }
}

func (madeUp) CategoryText(text string) string { return text }
