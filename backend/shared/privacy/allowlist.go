package privacy

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

// AllowList rebuilds a message from what is known to be safe to send: words on
// safeWords, amounts with a currency, dates, times and the last four digits of
// a card or account. Everything else becomes a numbered blank, "[name 1]" or
// "[number 2]", so what the rule doesn't know is left out instead of sent.
//
// Keep words out of safeWords that name places, people or parts of an address
// (road, flat, block, sector, main, new). A word that is on it is sent
// wherever it stands, also inside a name.
func AllowList(text string) string {
	safe, _ := AllowListBlanks(text)
	return safe
}

// AllowListBlanks is AllowList with what each blank stands for, to turn a
// model's answer back on this side.
func AllowListBlanks(text string) (string, map[string]string) {
	// Before recognizing an account ending, discard credentials such as the
	// four digits in "use this OTP to verify your account 4829".
	text = secretSpans(text, "*").apply(text)
	b := blanks{given: map[string]string{}, values: map[string]string{}}
	at := 0
	for _, m := range safeValueRe.FindAllStringSubmatchIndex(text, -1) {
		// The value is whichever group matched; what leads up to it is read as
		// words like the rest.
		for g := 2; g < len(m); g += 2 {
			if m[g] < 0 || !standsAlone(text, m[g], m[g+1]) ||
				(g/2 == shortDateGroup || g/2 == accountGroup) && !safeNext(text[m[g+1]:]) {
				continue
			}
			b.words(text[at:m[g]])
			b.keep(text[m[g]:m[g+1]])
			at = m[g+1]
			break
		}
	}
	b.words(text[at:])
	b.flush()
	return strings.TrimSpace(b.out.String()), b.values
}

const (
	dayRe      = `(?:[12]\d|3[01]|0?[1-9])`
	monthNoRe  = `(?:1[0-2]|0?[1-9])`
	monthRe    = `(?i:jan(?:uary)?|feb(?:ruary)?|mar(?:ch)?|apr(?:il)?|may|june?|july?|aug(?:ust)?|sept?(?:ember)?|oct(?:ober)?|nov(?:ember)?|dec(?:ember)?)`
	yearFullRe = `20[23]\d`
	yearAnyRe  = `(?:20)?[23]\d\b`

	// The groups of safeValueRe that could still begin an address, as in
	// "on 8-2-26 Rose Villa".
	shortDateGroup = 6
	accountGroup   = 9
)

var (
	// A number alone is never safe: it could be a flat, a pincode or a code.
	// Each kind needs something beside it that says what it is.
	safeValueRe = regexp.MustCompile(strings.Join([]string{
		`((?:₹|\b(?i:rs\.?|inr))[ ]?\d[\d,]{0,12}(?:\.\d{1,2})?)`,
		`\b(` + yearFullRe + `-` + monthNoRe + `-` + dayRe + `)`,
		`\b(` + dayRe + `[ -]` + monthRe + `,?[ -]` + yearAnyRe + `)`,
		`\b(` + monthRe + ` ` + dayRe + `, ` + yearFullRe + `)`,
		`\b(` + dayRe + `[/-]` + monthNoRe + `[/-]` + yearFullRe + `)`,
		// "8-2-26" is also a house number, so a short date needs its word.
		`\b(?i:on|by)[: ]{1,2}(` + dayRe + `[/-]` + monthNoRe + `[/-][23]\d)\b`,
		`\b(?i:date|dated)[: ]{1,2}(` + dayRe + `[/-]` + monthNoRe + `[/-][23]\d)\b`,
		`\b([01]?\d:[0-5]\d(?::[0-5]\d)?|2[0-3]:[0-5]\d(?::[0-5]\d)?)`,
		`(?i)\b(?:ending(?: in| with)?|card|a/c|acct?|account)(?: no\.?| number)?[: ]{0,2}((?:x+|\*+)?\d{4})`,
	}, "|"))

	pieceRe    = regexp.MustCompile(`\s+|\S+`)
	subPieceRe = regexp.MustCompile(`(?i)\ba/c\b|[\pL\pN\pM]+(?:['’]\pL+)?|[^\pL\pN\pM]`)
	// A web or mail address, or a name with parts joined by dots or underscores.
	joinedRe = regexp.MustCompile(`[@_\\]|://|[\pL\pN]\.[\pL\pN]`)
)

// standsAlone reports whether text[start:end] isn't part of a longer number,
// name or address.
func standsAlone(text string, start, end int) bool {
	const joins = "-/_@#&+,"
	if start > 0 && (isDigit(text[start-1]) || isLetter(text[start-1]) || strings.IndexByte("-/_@#&+.,", text[start-1]) >= 0) {
		return false
	}
	if end == len(text) {
		return true
	}
	if isDigit(text[end]) || isLetter(text[end]) {
		return false
	}
	more := end+1 < len(text) && (isDigit(text[end+1]) || isLetter(text[end+1]))
	if text[end] == '.' || text[end] == ':' {
		return end+1 == len(text) || !isDigit(text[end+1]) || text[end] == ':'
	}
	return !(more && strings.IndexByte(joins, text[end]) >= 0)
}

var nextWordRe = regexp.MustCompile(`^[^\pL\pN.]*([\pL\pN]+)`)

// safeNext reports whether the next word in the sentence, if any, is a safe one.
func safeNext(rest string) bool {
	next := nextWordRe.FindStringSubmatch(rest)
	return next == nil || safeWords[strings.ToLower(next[1])]
}

// blanks writes the rebuilt text. Things left out next to each other share one
// blank, so not even their number shows.
type blanks struct {
	out     strings.Builder
	given   map[string]string // by what was left out
	values  map[string]string // what was left out, by blank
	pending []string
	space   string // seen since the last thing written
}

func (b *blanks) words(text string) {
	for _, piece := range pieceRe.FindAllString(text, -1) {
		if strings.TrimSpace(piece) == "" {
			if strings.Contains(piece, "\n") {
				b.space = "\n"
			} else if b.space == "" {
				b.space = " "
			}
			continue
		}
		if joinedRe.MatchString(strings.TrimRight(piece, ".,")) || joinsUnsafe(piece) {
			b.pending = append(b.pending, piece)
			continue
		}
		for _, part := range subPieceRe.FindAllString(piece, -1) {
			switch {
			case safeWords[strings.ToLower(strings.ReplaceAll(part, "’", "'"))]:
				b.keep(part)
			case strings.Contains(".,:;!?()/-", part):
				if len(b.pending) == 0 { // else it is inside what is left out
					b.keep(part)
				}
			default:
				b.pending = append(b.pending, part)
			}
		}
	}
}

// joinsUnsafe reports a piece such as "26/A" or "Kunj-May", where a safe word
// is only part of something longer.
func joinsUnsafe(piece string) bool {
	if !strings.ContainsAny(piece, "-/#&+,'’") {
		return false
	}
	words, unsafe := 0, false
	for _, part := range subPieceRe.FindAllString(piece, -1) {
		if strings.IndexFunc(part, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) < 0 {
			continue
		}
		words++
		unsafe = unsafe || !safeWords[strings.ToLower(strings.ReplaceAll(part, "’", "'"))]
	}
	return words > 1 && unsafe
}

func (b *blanks) keep(safe string) {
	space := b.space
	b.flush()
	if b.out.Len() > 0 {
		b.out.WriteString(space)
	}
	b.out.WriteString(safe)
	b.space = ""
}

func (b *blanks) flush() {
	if len(b.pending) == 0 {
		return
	}
	left := strings.Join(b.pending, " ")
	value := strings.ToLower(left)
	b.pending = nil
	blank, ok := b.given[value]
	if !ok {
		kind := "number"
		if strings.IndexFunc(value, func(r rune) bool { return r > 127 || isLetter(byte(r)) }) >= 0 {
			kind = "name"
		}
		blank = fmt.Sprintf("[%s %d]", kind, len(b.given)+1)
		b.given[value], b.values[blank] = blank, left
	}
	if b.out.Len() > 0 {
		b.out.WriteString(" ")
	}
	b.out.WriteString(blank)
}

var safeWords = func() map[string]bool {
	set := map[string]bool{}
	for _, w := range strings.Fields(`
		a an the this that these those and or but if when while until before after as than then also only
		of to from in on at by for with without into onto towards via through under over between within
		i we you your yours our ours us it its they them their me my
		is are was were be been being has have had do does did will would can could should may must shall
		not don't didn't isn't won't cannot can't haven't wasn't you've you're we're we've it's any all each every some other another more most less least same such
		what which who how why where there here now today tomorrow yesterday soon again already just still yet never always
		day days week weeks weekly month months monthly year years yearly annual annually daily date dated time
		january february march april june july august september october november december
		jan feb mar apr jun jul aug sep sept oct nov dec
		a/c ac acct account accounts card cards credit credited debit debited credits debits bank banking banks
		transaction transactions txn payment payments pay paid paying payable payee payer transfer transferred transfers
		purchase purchased purchases spent spend spending sent send received receive withdrawn withdrawal deposit deposited
		refund refunded refunds reversal reversed cashback reward rewards
		amount amounts total subtotal balance available avl bal limit outstanding due dues overdue minimum maximum min max
		upi vpa neft imps rtgs nach ecs atm pos emi emis ref reference id rrn utr umrn
		rs inr rupees fee fees charge charges charged interest tax taxes gst incl including inclusive excluding
		successful successfully success failed failure unsuccessful declined bounced rejected pending processed completed complete
		low insufficient funds unable attempt attempted retry try could
		mandate mandates e-mandate autopay auto automatic automatically standing instruction instructions si recurring
		registered register registration created set setup up start started starts end ends ended frequency
		cancelled canceled cancel paused changed updated update active activated
		bill bills billing billed invoice invoices premium policy renewal renew renews renewed subscription subscriptions subscribe
		unsubscribe subscribed loan loans instalment installment plan rental usage postpaid prepaid recharge recharged
		statement statements summary attached attachment attachments pdf document password protected generated ready download
		order orders ordered receipt receipts booking booked confirmation confirm confirmed confirms thank thanks delivery delivered
		deliver arriving shipped shipping dispatched item items quantity qty price product products delivery refundable
		otp code codes verification verify verified pin cvv login log sign signin security secure valid expires expire expired share
		enter request requested requests authorise authorised authorize authorized unauthorised unauthorized fraud dispute report
		dear customer customers hello hi greetings regards sincerely warm team user member subject
		alert alerts notice notification notifications reminder upcoming next previous last current new
		inform informed informing information details detail using used use made make done make been get got see check
		please note important kindly click tap visit call contact help helpline support email mail sms message messages reply app online
		offer offers free sale discount off win won eligible apply applied terms conditions increase upgrade exclusive save deal deals
		newsletter read reading story stories article articles post posts edition issue subscribers follow followers
		sender late keep savings merchant wallet money method methods mode type status scheduled schedule taken debiting
		ending masked number numbers name device yes thank based against per
		workflow workflows run runs job jobs build builds deploy deployed deployment deployments pipeline repository repo commit commits
		pull push merge merged validate validation annotations test tests testing software server servers uptime downtime incident error errors
		warning warnings minute minutes second seconds hour hours thread because receiving manage settings
		if didn't did not you're toll-free international domestic queries query concerns questions question
	`) {
		set[w] = true
	}
	delete(set, "new") // Rs. 500 from New Delhi
	delete(set, "ac")
	return set
}()
