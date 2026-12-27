// Package privacy decides what a model may see. Every model call and every
// trace of one goes through it: account numbers, contact details and
// credentials always become aliases, and a model's own rule can hold back
// single transactions or all amounts. Aliases are turned back into the real
// values in what the model answers, so nothing downstream sees them.
package privacy

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

const hiddenAmount = "[amount hidden]"

var (
	uuidRe = regexp.MustCompile(`(?i)\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`)
	dateRe = regexp.MustCompile(`\b\d{4}-\d{2}(?:-\d{2})?(?:[T ]\d{2}:\d{2}(?::\d{2})?(?:\.\d+)?)?\b`)
	timeRe = regexp.MustCompile(`\b\d{1,2}:\d{2}(?::\d{2})?(?:\.\d+)?\b`)

	secretRe = regexp.MustCompile(`(?i)\bbearer\s+[a-z0-9._~+/=-]{12,}` +
		`|\beyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]*` +
		`|\b(?:sk|pk|rk|pw|ghp|gho|xox[abp]|ya29)[-_.][A-Za-z0-9._-]{16,}` +
		`|\bAIza[A-Za-z0-9_-]{30,}`)
	// The value after the label is the secret; the label stays.
	labelledSecretRe = regexp.MustCompile(`(?i)\b(?:password|passwd|passcode|otp|cvv|cvc|mpin|upi pin|atm pin|api[ _-]?key|access[ _-]?token|refresh[ _-]?token|client[ _-]?secret)\b["']?\s*(?:is|:|=)\s*["']?([^\s"',;<>]{3,})`)

	// Words that say a short code nearby is one to keep private.
	codeWordRe = regexp.MustCompile(`(?i)\b(?:otp|cvv|cvc|mpin)(?:\b|\d)|\b(?:one[ -]time (?:password|passcode|code|pin)|(?:verification|security|confirmation|authentication|sign[ -]?in|log[ -]?in) code|passcode|upi pin|atm pin)|\benter (?:this|the) code`)
	// An email's lines are joined without a space (emailtext.Plain), so a number
	// can touch the next word: nothing here may count on a word boundary.
	codeRe        = regexp.MustCompile(`\d{3}[ -]\d{3}|\d+`)
	moneyBeforeRe = regexp.MustCompile(`(?i)(?:₹|\$|€|£|\brs\.?|\binr|\busd)\s*$`)
	moneyAfterRe  = regexp.MustCompile(`(?i)^(?:[.,]\d|\s*(?:rupees|inr|rs)\b)`)

	// What shows a number near a code word is the alert's own after all: money,
	// or the end of an account or card. A bare "account 482913" is too close to
	// "to verify your account 482913", so it takes four digits at most.
	// A period before a digit also occurs in Rs. 500 and in decimals.
	sentenceEndRe   = regexp.MustCompile(`[.!?][\s"')]*(?:[A-Z]|$)|\n`)
	codeFollowsRe   = regexp.MustCompile(`(?i)^\s*(?:is\b|as\b|:|-)`)
	amountLabelRe   = regexp.MustCompile(`(?i)\b(?:bal|lmt|amt|amount)[ \t.:=-]*$`)
	amountWordRe    = regexp.MustCompile(`(?i)\b(?:(?:bal(?:ance)?|lmt|limit|amt|amount)(?:[ \t]+is)?|dues?|paid|spent|debited|credited|withdrawn|(?:payment|purchase|transaction|txn|transfer|withdrawal|emi|bill|sum)[ \t]+of)[ \t.:=-]*(?:(?:of|by|for|with)[ \t]+)?$`)
	amountVerbRe    = regexp.MustCompile(`(?i)^[ \t]*(?:(?:has been|have been|was|were|is)[ \t]+)?(?:debited|credited|spent|paid|withdrawn|transferred|received)\b`)
	accountLabelRe  = regexp.MustCompile(`(?i)(?:a/c|\bacct?\b|\b(?:account|card)[ \t]+(?:no\b|number|ending))[ \t.:]*(?:no\b|number|in\b|with\b)?[ \t.:]*$`)
	accountEndingRe = regexp.MustCompile(`(?i)\b(?:account|card)[ \t]+$`)
	signInRe        = regexp.MustCompile(`(?i)\b(?:verify|confirm|access|activate|unlock|secure|log[ -]?in|sign[ -]?in)\b[^.\n]*$`)

	addressRe = regexp.MustCompile(`[A-Za-z0-9](?:[A-Za-z0-9._%+-]*[A-Za-z0-9_%+-])?@[A-Za-z0-9](?:[A-Za-z0-9-]*[A-Za-z0-9])?(?:\.[A-Za-z0-9-]*[A-Za-z0-9])*`)
	panRe     = regexp.MustCompile(`\b[A-Z]{3}[ABCFGHLJPT][A-Z]\d{4}[A-Z]`)
	phoneRe   = regexp.MustCompile(`(?:\+91|\b91|\b0)?[ -]?[6-9]\d{4}[ -]?\d{5}`)
	// Any long number, in one run or in a card's groups of four.
	numberRe = regexp.MustCompile(`\d{4}(?:[ -]\d{4}){2,3}(?:[ -]\d{1,3})?|\d{6,}`)
	// A number this close after one of these words is an account or card.
	accountWordRe = regexp.MustCompile(`(?i)(?:a/c|\bacct?\b|\baccounts?|\bcard|\bcust(?:omer)?\s*id|\bcrn|\bfolio|\baadhaar|\baadhar|\bloan|\biban)[^0-9\n]{0,24}$`)
	refWordRe     = regexp.MustCompile(`(?i)(?:\bref(?:erence)?|\brrn|\butr|\btransaction|\btxn|\bupi|\bimps|\bneft|\border|\binvoice)[^0-9\n]{0,28}$`)

	amountRe = regexp.MustCompile(`(?i)(?:₹|\$|€|£|\brs\.?|\binr\b|\busd\b)\s*-?\d[\d,]*(?:\.\d+)?(?:\s?(?:k|lakhs?|lacs?|crores?|cr|l)\b)?` +
		`|\d[\d,]*(?:\.\d+)?\s*(?:rupees|dollars|inr|rs|lakhs?|lacs?|crores?)\b` +
		`|\d{1,3}(?:,\d{2,3})+(?:\.\d+)?|\d+\.\d+|\d{3,}|\b\d+k\b`)
	yearRe  = regexp.MustCompile(`^(?:19|20)\d\d$`)
	aliasRe = regexp.MustCompile(`\[(?:account|card|phone|number|PAN) \d+(?: ending \d{4})?\]`)
	tailRe  = regexp.MustCompile(`(?i)(?:ending(?:\s+(?:in|with))?|x+|\*+)\s*\d{4}\b`)
)

// aliases remembers the alias given to each value, so a value keeps its alias
// through a conversation and the alias can be turned back.
type aliases struct {
	byValue map[string]string
	values  map[string]string // alias → value
	counts  map[string]int
	// key makes aliases that depend only on the value, for text whose masked
	// form is stored and compared later. Empty numbers them in order.
	key []byte
	// secrets are the values removed for good. They have no alias.
	secrets map[string]bool
}

func newAliases() *aliases {
	return &aliases{byValue: map[string]string{}, values: map[string]string{}, counts: map[string]int{}, secrets: map[string]bool{}}
}

func (a *aliases) next(kind, value string) string {
	if len(a.key) > 0 {
		mac := hmac.New(sha256.New, a.key)
		mac.Write([]byte(value))
		return hex.EncodeToString(mac.Sum(nil))[:8]
	}
	a.counts[kind]++
	return fmt.Sprint(a.counts[kind])
}

func (a *aliases) give(kind, value string) string {
	if alias, ok := a.byValue[value]; ok {
		return alias
	}
	if _, ok := a.values[value]; ok {
		return value // already an alias
	}
	var alias string
	n := a.next(kind, value)
	switch kind {
	case "email", "upi":
		name := map[string]string{"email": "person", "upi": "upi"}[kind]
		alias = name + n + value[strings.LastIndex(value, "@"):]
	case "phone", "PAN":
		alias = fmt.Sprintf("[%s %s]", kind, n)
	default:
		digits := digitsOf(value)
		alias = fmt.Sprintf("[%s %s ending %s]", kind, n, digits[len(digits)-4:])
	}
	a.byValue[value] = alias
	a.values[alias] = value
	return alias
}

func digitsOf(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)
}

// span is a piece of text to replace. An empty with leaves it alone but keeps
// later rules off it.
type span struct {
	start, end int
	with       string
}

type spans []span

func (s spans) covers(start, end int) bool {
	for _, x := range s {
		if start < x.end && end > x.start {
			return true
		}
	}
	return false
}

func (s spans) apply(text string) string {
	sort.Slice(s, func(i, j int) bool { return s[i].start < s[j].start })
	var b strings.Builder
	at := 0
	for _, x := range s {
		if x.with == "" {
			continue
		}
		b.WriteString(text[at:x.start])
		b.WriteString(x.with)
		at = x.end
	}
	b.WriteString(text[at:])
	return b.String()
}

func keep(text string, res ...*regexp.Regexp) spans {
	var out spans
	for _, re := range res {
		for _, m := range re.FindAllStringIndex(text, -1) {
			out = append(out, span{start: m[0], end: m[1]})
		}
	}
	return out
}

// secretSpans is shared by identifier masking and the cloud allow-list.
// A credential is never a reversible alias or a restorable blank.
func secretSpans(text, replacement string) spans {
	done := keep(text, uuidRe, dateRe, aliasRe)
	remove := func(start, end int) {
		if !done.covers(start, end) {
			done = append(done, span{start, end, replacement})
		}
	}
	for _, m := range secretRe.FindAllStringIndex(text, -1) {
		remove(m[0], m[1])
	}
	// An extracted field can repeat a code far from its label. Hide it there
	// too, including when the bank grouped the original digits in threes.
	hidden := map[string]bool{}
	for _, m := range codes(text) {
		hidden[digitsOf(text[m[0]:m[1]])] = true
	}
	if len(hidden) > 0 {
		for _, m := range codeRe.FindAllStringIndex(text, -1) {
			if hidden[digitsOf(text[m[0]:m[1]])] {
				remove(m[0], m[1])
			}
		}
	}
	for _, m := range labelledSecretRe.FindAllStringSubmatchIndex(text, -1) {
		// "password is required" isn't one; "password: hunter" is.
		if strings.ContainsAny(text[m[2]:m[3]], "0123456789") || strings.ContainsAny(text[m[0]:m[2]], ":=") {
			remove(m[2], m[3])
		}
	}
	return done
}

// identifiers masks what says whose money it is: account and card numbers,
// phone numbers, email and UPI addresses, PANs, and any credential.
func (a *aliases) identifiers(text string) string {
	if text == "" {
		return text
	}
	done := secretSpans(text, "[secret removed]")
	for _, m := range done {
		if m.with != "" {
			a.secrets[text[m.start:m.end]] = true
		}
	}
	add := func(start, end int, with string) {
		if !done.covers(start, end) {
			done = append(done, span{start, end, with})
		}
	}
	for _, m := range addressRe.FindAllStringIndex(text, -1) {
		value := text[m[0]:m[1]]
		local, domain, _ := strings.Cut(value, "@")
		kind := "email"
		if !strings.Contains(domain, ".") {
			// A payment address of letters only reads like the shop or person's
			// name, which the payee name says anyway.
			if len(digitsOf(local)) < 4 {
				continue
			}
			kind = "upi"
		}
		add(m[0], m[1], a.give(kind, value))
	}
	for _, m := range panRe.FindAllStringIndex(text, -1) {
		add(m[0], m[1], a.give("PAN", text[m[0]:m[1]]))
	}
	for _, m := range numberRe.FindAllStringIndex(text, -1) {
		start, end := m[0], m[1]
		if done.covers(start, end) {
			continue
		}
		value := text[start:end]
		digits := digitsOf(value)
		// Part of a decimal or a grouped amount isn't an identifier.
		if start > 1 && (text[start-1] == '.' || text[start-1] == ',') && isDigit(text[start-2]) {
			continue
		}
		if end+1 < len(text) && (text[end] == '.' || text[end] == ',') && isDigit(text[end+1]) {
			continue
		}
		before := text[max(0, start-48):start]
		for !utf8.ValidString(before) {
			before = before[1:]
		}
		account, ref := accountWordRe.FindStringIndex(before), refWordRe.FindStringIndex(before)
		// The nearer word wins: "from your account, ref 412345678901".
		if account != nil && ref != nil {
			if ref[0] > account[0] {
				account = nil
			} else {
				ref = nil
			}
		}
		switch {
		case account != nil:
			kind := "account"
			if strings.Contains(strings.ToLower(before[account[0]:]), "card") {
				kind = "card"
			}
			add(start, end, a.give(kind, value))
		case (len(digits) == 10 && digits[0] >= '6'), len(digits) == 12 && strings.HasPrefix(digits, "91") && digits[2] >= '6' && ref == nil:
			add(start, end, a.give("phone", value))
		case len(digits) == 12, ref != nil && len(digits) < 13:
			// A bank's reference for one payment (a UPI RRN has 12 digits).
		case len(digits) >= 9 && end-start < 24:
			add(start, end, a.give("number", value))
		}
	}
	for _, m := range phoneRe.FindAllStringIndex(text, -1) {
		if touchesDigit(text, m[0], m[1]) {
			continue
		}
		if !done.covers(m[0], m[1]) {
			lead := len(text[m[0]:m[1]]) - len(strings.TrimLeft(text[m[0]:m[1]], " -"))
			add(m[0]+lead, m[1], a.give("phone", text[m[0]+lead:m[1]]))
		}
	}
	return done.apply(text)
}

// choice masks text offered as an answer about a question masked before it. It
// must hide what the question hides, though it lacks the words around it that
// said what the value was. ok is false for a secret or part of a masked value.
func (a *aliases) choice(text, question, masked string) (_ string, ok bool) {
	if text == "" {
		return "", false
	}
	if !strings.ContainsAny(text, "0123456789@") {
		return text, !a.secrets[text]
	}
	// A candidate must come from the message. In particular, never re-add a
	// raw value that disappeared when the cloud adapter rebuilt the text.
	if !strings.Contains(question, text) {
		return "", false
	}
	for secret := range a.secrets {
		if containsValue(text, secret) || containsValue(secret, text) {
			return "", false
		}
	}
	longest := "" // a payment address can hold a phone number with its own alias
	for value := range a.byValue {
		if len(value) > len(longest) && containsValue(text, value) {
			longest = value
		}
	}
	if longest != "" {
		text = strings.Replace(text, longest, a.byValue[longest], 1)
	}
	return text, containsValue(masked, text)
}

// containsValue reports whether text has value in it, not as part of a longer
// number.
func containsValue(text, value string) bool {
	for at := 0; ; {
		i := strings.Index(text[at:], value)
		if i < 0 {
			return false
		}
		start, end := at+i, at+i+len(value)
		if (!isDigit(value[0]) || start == 0 || !isDigit(text[start-1])) &&
			(!isDigit(value[len(value)-1]) || end == len(text) || !isDigit(text[end])) {
			return true
		}
		at = start + 1
	}
}

// codes finds one-time codes and card or UPI pins: a short number near a word
// for one, on either side, that isn't an amount, a year or an account ending.
func codes(text string) [][]int {
	words := codeWordRe.FindAllStringIndex(text, -1)
	if len(words) == 0 {
		return nil
	}
	var out [][]int
	tails := keep(text, tailRe)
	for _, m := range codeRe.FindAllStringIndex(text, -1) {
		if n := len(digitsOf(text[m[0]:m[1]])); n < 3 || n > 8 || touchesDigit(text, m[0], m[1]) {
			continue
		}
		near := false
		for _, w := range words {
			// "OTP482913" gives the word the code's first digit.
			if m[0] >= w[1]-1 && m[0]-w[1] <= 90 || m[1] <= w[0] && w[0]-m[1] <= 40 {
				near = near || !ownNumber(text, m, w)
			}
		}
		if !near || tails.covers(m[0], m[1]) || yearRe.MatchString(text[m[0]:m[1]]) ||
			moneyBeforeRe.MatchString(text[:m[0]]) || moneyAfterRe.MatchString(text[m[1]:]) ||
			m[0] > 1 && (text[m[0]-1] == '.' || text[m[0]-1] == ',') && isDigit(text[m[0]-2]) {
			continue
		}
		out = append(out, m)
	}
	return out
}

// ownNumber reports whether the number at m is the message's own (an amount,
// or the end of an account) and only happens to be near the code word at w, as
// in "A/c 1234 debited. Never share your OTP". When unsure it says no.
func ownNumber(text string, m, w []int) bool {
	before, after := text[max(0, m[0]-80):m[0]], text[m[1]:]
	if m[0] >= w[1]-1 {
		if !sentenceEndRe.MatchString(text[w[1]:max(w[1], m[0])]) {
			return amountLabelRe.MatchString(before)
		}
	} else if between := text[m[1]:w[0]]; codeFollowsRe.MatchString(between) &&
		!sentenceEndRe.MatchString(between) && !amountVerbRe.MatchString(after) {
		return false // "482913 is your OTP"
	}
	if amountWordRe.MatchString(before) || amountVerbRe.MatchString(after) || accountLabelRe.MatchString(before) {
		return true
	}
	return m[1]-m[0] <= 4 && accountEndingRe.MatchString(before) && !signInRe.MatchString(before)
}

// touchesDigit reports whether text[start:end] is part of a longer number.
func touchesDigit(text string, start, end int) bool {
	return start > 0 && isDigit(text[start-1]) || end < len(text) && isDigit(text[end])
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// restore turns the aliases in a model's answer back into the real values.
func (a *aliases) restore(text string) string {
	if len(a.values) == 0 || text == "" {
		return text
	}
	pairs := make([]string, 0, 2*len(a.values))
	for alias, value := range a.values {
		pairs = append(pairs, alias, value)
	}
	return strings.NewReplacer(pairs...).Replace(text)
}

// held is how much of the end of text could be the start of an alias.
func (a *aliases) held(text string) int {
	most := 0
	for alias := range a.values {
		for n := min(len(alias)-1, len(text)); n > most; n-- {
			if strings.HasSuffix(text, alias[:n]) {
				most = n
				break
			}
		}
	}
	return most
}

// amounts hides every number that could be money. Dates, years, times,
// percentages and masked account endings stay.
func amounts(text string) string {
	done := keep(text, uuidRe, dateRe, timeRe, aliasRe, tailRe)
	for _, m := range amountRe.FindAllStringIndex(text, -1) {
		start, end := m[0], m[1]
		value := text[start:end]
		if done.covers(start, end) || yearRe.MatchString(value) || (end < len(text) && text[end] == '%') {
			continue
		}
		if start > 0 && (isDigit(text[start-1]) || isLetter(text[start-1])) && isDigit(value[0]) {
			continue // part of a name or a code
		}
		done = append(done, span{start, end, hiddenAmount})
	}
	return done.apply(text)
}

func isLetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_' }

// StableMask masks identifiers with aliases that depend only on the value and
// key, so text masked today still matches the same text masked last year. It's
// for embeddings, which are stored and compared.
func StableMask(key []byte, text string) string {
	a := newAliases()
	a.key = key
	return a.identifiers(text)
}
