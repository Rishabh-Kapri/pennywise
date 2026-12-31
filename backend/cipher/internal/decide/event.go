package decide

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Event is something going on in a person's life, in their own words, and the
// days it says. Only the days are worked out here: what belongs to it is the
// model's to judge.
type Event struct {
	Text string `json:"text"`
	// Start and End are days at midnight UTC. Without an End it has no known
	// end; without either it may matter at any time.
	Start *time.Time `json:"start,omitempty"`
	End   *time.Time `json:"end,omitempty"`
}

const (
	// Flights are booked long before a trip, and refunds come after it.
	eventBefore = 270 * 24 * time.Hour
	eventAfter  = 60 * 24 * time.Hour
)

const monthNames = `jan(?:uary)?|feb(?:ruary)?|mar(?:ch)?|apr(?:il)?|may|june?|july?|aug(?:ust)?|sept?(?:ember)?|oct(?:ober)?|nov(?:ember)?|dec(?:ember)?`

var (
	// The groups are day, month, year; then day, month name, year; then a month
	// name on its own and its year.
	eventDateRe = regexp.MustCompile(`(?i)\b(\d{1,2})[/.-](\d{1,2})(?:[/.-](\d{4}|\d{2}))?\b|` +
		`\b(\d{1,2})(?:st|nd|rd|th)?\s+(` + monthNames + `)\b(?:,?\s+(\d{4}))?|\b(` + monthNames + `)\b(?:\s+(\d{4}))?`)
	// "10 to 22 dec": the first day borrows the second's month.
	eventSpanRe = regexp.MustCompile(`(?i)\b(\d{1,2})(?:st|nd|rd|th)?\s*(?:to|-|–|until|till)\s*(\d{1,2})(?:st|nd|rd|th)?\s+(` + monthNames + `)\b`)
	eventYearRe = regexp.MustCompile(`\b(20\d{2})\b`)
	untilRe     = regexp.MustCompile(`(?i)\b(?:until|till|by|through)\s*$`)
)

type foundDay struct {
	day, month, year int
	wholeMonth       bool
	until            bool
}

// ParseEvent reads the days from what somebody typed, day before month. A year
// that isn't given is the one that puts it closest to near.
func ParseEvent(text string, near time.Time) Event {
	text = strings.Join(strings.Fields(text), " ")
	e := Event{Text: text}
	spelled := eventSpanRe.ReplaceAllString(text, "$1 $3 to $2 $3")
	var found []foundDay
	for _, m := range eventDateRe.FindAllStringSubmatchIndex(spelled, -1) {
		group := func(i int) string {
			if m[2*i] < 0 {
				return ""
			}
			return spelled[m[2*i]:m[2*i+1]]
		}
		number := func(i int) int { n, _ := strconv.Atoi(group(i)); return n }
		d := foundDay{until: untilRe.MatchString(spelled[:m[0]])}
		switch {
		case group(1) != "":
			d.day, d.month, d.year = number(1), number(2), number(3)
		case group(4) != "":
			d.day, d.month, d.year = number(4), monthOf(group(5)), number(6)
		default:
			// "may" is also just a word, so a bare month needs a sign of a date.
			if strings.EqualFold(group(7), "may") && !d.until && group(8) == "" {
				continue
			}
			d.day, d.month, d.year, d.wholeMonth = 1, monthOf(group(7)), number(8), true
		}
		if d.year > 0 && d.year < 100 {
			d.year += 2000
		}
		if d.month >= 1 && d.month <= 12 && d.day >= 1 && d.day <= 31 {
			found = append(found, d)
		}
	}
	if len(found) == 0 {
		return e
	}
	found = found[:min(len(found), 2)]
	year := found[len(found)-1].year
	if year == 0 {
		year = found[0].year
	}
	if m := eventYearRe.FindString(text); year == 0 && m != "" {
		year, _ = strconv.Atoi(m)
	}
	guessed := year == 0
	if guessed {
		year = near.Year()
	}
	day := func(d foundDay, y int, last bool) time.Time {
		if d.wholeMonth && last {
			return time.Date(y, time.Month(d.month)+1, 0, 0, 0, 0, 0, time.UTC)
		}
		return time.Date(y, time.Month(d.month), d.day, 0, 0, 0, 0, time.UTC)
	}
	if len(found) == 1 {
		end := day(found[0], year, true)
		if guessed {
			end = closest(end, near)
		}
		e.End = &end
		if !found[0].until {
			start := day(found[0], end.Year(), false)
			e.Start = &start
		}
		return e
	}
	end := day(found[1], year, true)
	startYear := found[0].year
	if startYear == 0 {
		startYear = year
	}
	start := day(found[0], startYear, false)
	if end.Before(start) { // 28 Dec to 4 Jan
		if found[1].year != 0 || !guessed {
			start = start.AddDate(-1, 0, 0)
		} else {
			end = end.AddDate(1, 0, 0)
		}
	}
	if guessed {
		moved := closest(start, near)
		end = end.AddDate(moved.Year()-start.Year(), 0, 0)
		start = moved
	}
	e.Start, e.End = &start, &end
	return e
}

func monthOf(name string) int {
	return strings.Index("janfebmaraprmayjunjulaugsepoctnovdec", strings.ToLower(name[:3]))/3 + 1
}

// closest moves a day by a year when that brings it nearer.
func closest(day, near time.Time) time.Time {
	best := day
	for _, years := range []int{-1, 1} {
		if other := day.AddDate(years, 0, 0); other.Sub(near).Abs() < best.Sub(near).Abs() {
			best = other
		}
	}
	return best
}

// Matters reports whether the event could have to do with a payment on day.
func (e Event) Matters(day time.Time) bool {
	return (e.Start == nil || !day.Before(e.Start.Add(-eventBefore))) && (e.End == nil || !day.After(e.End.Add(eventAfter)))
}

// kindRe names the kind of thing an event is. A cloud model is told it though
// the event's own words are hidden, so only add words that give nothing away.
var kindRe = regexp.MustCompile(`(?i)\b(trip|travell?ing|holiday|vacation|wedding|moving|exam|studying|festival|conference)\b`)

func (e Event) kind() string { return strings.ToLower(kindRe.FindString(e.Text)) }

func days(from, to time.Time) int { return int(to.Sub(from).Hours() / 24) }

// when says where day falls, so a model needn't do sums with dates.
func (e Event) when(day time.Time) string {
	const layout = "2 January 2006"
	var span, place string
	switch {
	case e.Start == nil && e.End == nil:
		return "no dates given"
	case e.Start == nil:
		span = "until " + e.End.Format(layout)
	case e.End == nil:
		span = "from " + e.Start.Format(layout)
	case e.Start.Equal(*e.End):
		span = "on " + e.Start.Format(layout)
	default:
		span = "from " + e.Start.Format(layout) + " to " + e.End.Format(layout)
	}
	switch {
	case e.Start != nil && day.Before(*e.Start):
		place = fmt.Sprintf("this payment is %s before it starts", count(days(day, *e.Start), "day"))
	case e.End != nil && day.After(*e.End):
		place = fmt.Sprintf("this payment is %s after it ended", count(days(*e.End, day), "day"))
	case e.Start != nil && e.End != nil && !e.Start.Equal(*e.End):
		place = fmt.Sprintf("this payment is on day %d of %d", days(*e.Start, day)+1, days(*e.Start, *e.End)+1)
	default:
		place = "this payment is during it"
	}
	return span + "; " + place
}

func count(n int, thing string) string {
	if n == 1 {
		return "1 " + thing
	}
	return fmt.Sprintf("%d %ss", n, thing)
}
