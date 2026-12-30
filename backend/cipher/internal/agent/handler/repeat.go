package handler

import (
	"strings"
	"unicode"
)

const (
	// repeatCopies in a row of one passage is a model that is stuck.
	repeatCopies = 5
	// A passage is this long, in bytes. Shorter ones turn up in tables and lists.
	minRepeat, maxRepeat = 24, 800
	// minRepeated is the least the copies must fill together.
	minRepeated = 400
	// repeatStep is how much new text is worth another look.
	repeatStep = 200
)

// repeatWatch notices when streamed text goes round in circles. A small model
// can, and then never stops by itself.
type repeatWatch struct{ seen int }

func (w *repeatWatch) stuck(text *strings.Builder) bool {
	if text.Len() < w.seen+repeatStep {
		return false
	}
	w.seen = text.Len()
	_, stuck := cutRepeats(text.String())
	return stuck
}

// cutRepeats returns text with one copy of the passage it ends by repeating.
func cutRepeats(text string) (string, bool) {
	for size := minRepeat; size <= min(maxRepeat, len(text)/repeatCopies); size++ {
		span := max(size*repeatCopies, minRepeated)
		if span > len(text) {
			continue
		}
		tail := text[len(text)-span:]
		if tail[size:] != tail[:span-size] || !strings.ContainsFunc(tail[:size], unicode.IsLetter) {
			continue
		}
		end := len(text)
		for end-2*size >= 0 && text[end-size:end] == text[end-2*size:end-size] {
			end -= size
		}
		return strings.ToValidUTF8(text[:end], ""), true
	}
	return text, false
}
