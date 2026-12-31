package decide

import (
	"fmt"
	"math"
	"strings"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"

	"github.com/google/uuid"
)

const longDay = "Monday 2 January 2006"

// prompt writes the situation down. Every word that came from the person or
// their bank goes through m.Hide, so a cloud model gets blanks for it. The rest
// is written here: numbers, days and category numbers.
func (s Situation) prompt(m ports.Decider, lookups []Lookup, mayLook bool, wrong string) (string, func(string) string) {
	// Collected first, so the same words get the same blank everywhere.
	var texts []string
	put := func(text string) func() string {
		at := len(texts)
		texts = append(texts, strings.Join(strings.Fields(text), " "))
		return func() string { return texts[at] }
	}
	putFacts := func(facts []Fact) (out []func() string) {
		for _, f := range facts {
			out = append(out, put(f.Text), put(strings.Join(f.Tags, ", ")))
		}
		return out
	}
	p := s.Payment
	merchant, message, place, paidBy := put(p.Merchant), put(p.Message), put(p.Place), put(p.PaidBy)
	var events, meanings, tags, looked []func() string
	for _, e := range s.Events {
		events = append(events, put(e.Text))
	}
	past, purchases := putFacts(s.Past), putFacts(s.Purchases)
	for _, text := range s.Meanings {
		meanings = append(meanings, put(text))
	}
	for _, text := range s.Tags {
		tags = append(tags, put(text))
	}
	found := make([][]func() string, len(lookups))
	for i, l := range lookups {
		looked = append(looked, put(l.For))
		found[i] = putFacts(l.Found)
	}
	hidden, restore := m.Hide(texts)
	texts = hidden

	number := map[uuid.UUID]int{}
	for i, c := range s.Categories {
		number[c.ID] = i + 1
	}
	var b strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }
	facts := func(list []Fact, text []func() string) {
		for i, f := range list {
			row := f.Day.Format("2 January 2006")
			if f.Amount != 0 {
				row += fmt.Sprintf(", %.2f", math.Abs(f.Amount))
			}
			row += ": " + text[2*i]()
			if f.CategoryID != nil && number[*f.CategoryID] > 0 {
				row += fmt.Sprintf(", category %d", number[*f.CategoryID])
			}
			if t := text[2*i+1](); t != "" {
				row += ", tagged " + t
			}
			line("- %s", row)
		}
	}

	line("PAYMENT")
	line("- to: %s", merchant())
	way := "money out"
	if p.MoneyIn {
		way = "money in"
	}
	currency := p.Currency
	if currency == "" {
		currency = "INR"
	}
	line("- amount: %.2f %s, %s", math.Abs(p.Amount), currency, way)
	when := p.Day.Format(longDay)
	if p.Clock != "" {
		when += " at " + p.Clock
	}
	line("- on: %s", when)
	if p.Channel != "" {
		line("- paid by: %s", p.Channel)
	}
	if text := paidBy(); text != "" {
		line("- who paid: %s, someone else in the household", text)
	} else {
		line("- who paid: the person the events below are about")
	}
	if text := place(); text != "" {
		line("- where their phone was: %s", text)
	}
	if text := message(); text != "" {
		line("- the message: %q", text)
	}

	line("\nGOING ON IN THEIR LIFE")
	if len(events) == 0 {
		line("Nothing they told us about.")
	}
	for i, e := range s.Events {
		about := e.when(p.Day)
		if kind := e.kind(); kind != "" {
			about = "about: " + kind + "; " + about
		}
		line("%d. %s (%s)", i+1, events[i](), about)
	}

	line("\nEARLIER PAYMENTS TO THE SAME PAYEE")
	if len(s.Past) == 0 {
		line("None they filed.")
	}
	facts(s.Past, past)
	if s.Usual != nil && number[*s.Usual] > 0 {
		line("They have settled on category %d for it.", number[*s.Usual])
	}
	if s.Repeats {
		line("About the same amount goes to it every month, like this one.")
	}
	if len(meanings) > 0 {
		line("\nWHAT THEY MEAN BY WORDS")
		for _, text := range meanings {
			line("- %s", text())
		}
	}
	if len(s.Purchases) > 0 {
		line("\nTHINGS THEY BOUGHT THAT MAY BE LIKE IT")
		facts(s.Purchases, purchases)
	}
	if len(tags) > 0 {
		line("\nTAGS THEY USE")
		for _, text := range tags {
			line("- %s", text())
		}
	}
	for i, l := range lookups {
		line("\nYOU LOOKED UP %q IN THEIR %s", looked[i](), strings.ToUpper(l.In))
		if len(l.Found) == 0 {
			line("Nothing was found.")
		}
		facts(l.Found, found[i])
	}
	line("\nCATEGORIES")
	for i, c := range s.Categories {
		name, about := m.CategoryText(c.Name), m.CategoryText(c.Description)
		if name == "" {
			name = "(name hidden)"
		}
		if about != "" {
			name += ": " + about
		}
		line("%d. %s", i+1, name)
	}
	if !mayLook {
		line("\nYou can't look anything up any more. File it or ask.")
	}
	if wrong != "" {
		line("\n%s", wrong)
	}
	return b.String(), restore
}
