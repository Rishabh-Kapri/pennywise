package cloud

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/privacy"
)

const blankPattern = `\[(?:name|number) \d+\]`

var (
	blankRe = regexp.MustCompile(blankPattern)
	tokenRe = regexp.MustCompile(blankPattern + `|\S+`)
	partyRe = regexp.MustCompile(`(?i)\b(?:to|at|towards|from|by|vpa|sender|merchant):?\s*(` + blankPattern + `)`)
	refRe   = regexp.MustCompile(`(?i)\b(?:ref|reference|utr|rrn|umrn)\b[^\[\n]{0,24}(` + blankPattern + `)`)
	refNoRe = regexp.MustCompile(`[A-Z]{0,11}\d{6,}`)
	vpaRe   = regexp.MustCompile(`[\w.-]+@[\w-]+(?:\.[\w-]+)*`)

	// transferRe marks a payment that can go to a person. A card's can't.
	transferRe = regexp.MustCompile(`(?i)\b(?:upi|vpa|imps|neft|rtgs|transfer(?:red)?|sent)\b`)
	cardRe     = regexp.MustCompile(`(?i)\bcard\b`)
)

// rebuilt is a message as a cloud model may see it, and what its blanks hide.
type rebuilt struct {
	original string
	text     string
	values   map[string]string
}

func rebuild(text string) rebuilt {
	safe, values := privacy.AllowListBlanks(text)
	return rebuilt{original: text, text: safe, values: values}
}

// restore puts the real words back in an answer. A blank the message doesn't
// have is dropped.
func (r rebuilt) restore(answer string) string {
	return strings.TrimSpace(blankRe.ReplaceAllStringFunc(answer, func(b string) string { return r.values[b] }))
}

// name is restore for a shop's name: without a payment address, or a code after
// a slash ("ACME Finance Ltd/123456789").
func (r rebuilt) name(answer string) string {
	words := slices.DeleteFunc(strings.Fields(r.restore(answer)), func(w string) bool { return strings.Contains(w, "@") })
	text, _, _ := strings.Cut(strings.Join(words, " "), "/")
	return strings.Trim(text, " .,-*")
}

// find returns the part of the rebuilt text that stands for value. What it
// returns can be sent: it only ever comes from that text.
func (r rebuilt) find(value string) (string, bool) {
	want := compact(value)
	if want == "" {
		return "", true
	}
	tokens := tokenRe.FindAllString(r.text, -1)
	for size := 1; size <= 6; size++ {
		for i := 0; i+size <= len(tokens); i++ {
			part := strings.Join(tokens[i:i+size], " ")
			if compact(r.restore(part)) == want || compact(r.name(part)) == want {
				return strings.Trim(part, " .,;:"), true
			}
		}
	}
	if len(want) < 3 {
		return "", false
	}
	for _, blank := range blankRe.FindAllString(r.text, -1) {
		if strings.Contains(compact(r.values[blank]), want) {
			return blank, true
		}
	}
	return "", false
}

// hold says why a shop's name must stay here, or "" when it may be sent. Only a
// name that is surely a shop's may: a message's other names are people and
// places.
func (r rebuilt) hold(shop string) string {
	words := strings.FieldsFunc(strings.ToLower(shop), func(c rune) bool { return !unicode.IsLetter(c) && !unicode.IsMark(c) && c != '\'' })
	switch {
	case shop == "":
		return "no shop was found"
	case strings.ContainsFunc(shop, unicode.IsDigit):
		return "it has a number in it"
	case strings.Contains(shop, "@"):
		return "it is a payment address"
	case strings.ContainsAny(shop, ",\n") || len(words) > 5 || len(shop) > 40:
		return "it is too long for a shop's name"
	}
	part, ok := r.find(shop)
	if !ok {
		return "it isn't in the message"
	}
	for _, blank := range blankRe.FindAllString(part, -1) {
		inPlace := strings.HasPrefix(r.text, blank)
		for _, m := range partyRe.FindAllStringSubmatch(r.text, -1) {
			inPlace = inPlace || m[1] == blank
		}
		if !inPlace {
			return "it isn't where a shop's name stands"
		}
	}
	isShop := false
	for _, w := range words {
		if privacy.AddressWord(w) {
			return "it reads like an address"
		}
		isShop = isShop || privacy.ShopWord(w)
	}
	byCard := cardRe.MatchString(r.original) && !transferRe.MatchString(r.original)
	if !byCard && !isShop && len(words) > 1 && privacy.LooksLikePerson(strings.Join(words, " "), "") {
		return "it could be a person"
	}
	return ""
}

// ref is the payment's reference. A model can't pick between numbers it isn't
// shown.
func (r rebuilt) ref() string {
	if m := refRe.FindStringSubmatch(r.text); m != nil {
		return refNoRe.FindString(r.values[m[1]])
	}
	return ""
}

// vpa is the other party's UPI address, when the message has just one. An email
// address has a dot after the @; a UPI address doesn't.
func (r rebuilt) vpa() string {
	found := ""
	for _, v := range vpaRe.FindAllString(r.original, -1) {
		_, bank, _ := strings.Cut(v, "@")
		if strings.Contains(bank, ".") || strings.EqualFold(v, found) {
			continue
		}
		if found != "" {
			return ""
		}
		found = strings.ToLower(v)
	}
	return found
}

func compact(s string) string {
	return strings.Map(func(c rune) rune {
		if unicode.IsLetter(c) || unicode.IsDigit(c) || unicode.IsMark(c) {
			return unicode.ToLower(c)
		}
		return -1
	}, s)
}
