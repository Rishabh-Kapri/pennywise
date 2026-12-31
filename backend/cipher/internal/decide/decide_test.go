package decide

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
)

func on(text string) time.Time {
	t, err := time.Parse(time.DateOnly, text)
	if err != nil {
		panic(err)
	}
	return t
}

func TestParseEvent(t *testing.T) {
	near := on("2026-12-15")
	for text, want := range map[string][2]string{
		"trip to japan 10/12 to 22/12 2026":      {"2026-12-10", "2026-12-22"},
		"trip to japan 10/12/2026 - 22/12/2026":  {"2026-12-10", "2026-12-22"},
		"Japan 10 Dec to 22 Dec":                 {"2026-12-10", "2026-12-22"},
		"japan 10-22 december":                   {"2026-12-10", "2026-12-22"},
		"goa, 28 dec to 4 jan":                   {"2026-12-28", "2027-01-04"},
		"goa 28/12 to 4/1":                       {"2026-12-28", "2027-01-04"},
		"goa 28/12/26 to 4/1/27":                 {"2026-12-28", "2027-01-04"},
		"ladakh 3rd june to 12th june 2027":      {"2027-06-03", "2027-06-12"},
		"preparing for a wedding until february": {"", "2027-02-28"},
		"wedding prep until 14 february 2027":    {"", "2027-02-14"},
		"conference on 9 january":                {"2027-01-09", "2027-01-09"},
		"moving in march 2027":                   {"2027-03-01", "2027-03-31"},
		"we may move to a bigger flat":           {"", ""},
		"saving for a car":                       {"", ""},
		"flat number 45/99, no date":             {"", ""},
		"trip from 10/12 to 22/12":               {"2026-12-10", "2026-12-22"},
	} {
		e := ParseEvent(text, near)
		got := [2]string{}
		for i, d := range []*time.Time{e.Start, e.End} {
			if d != nil {
				got[i] = d.Format(time.DateOnly)
			}
		}
		require.Equal(t, want, got, text)
	}
}

func TestWhenAnEventMatters(t *testing.T) {
	trip := ParseEvent("trip 10/12 to 22/12 2026", on("2026-12-15"))
	for day, want := range map[string]string{
		"2026-11-03": "from 10 December 2026 to 22 December 2026; this payment is 37 days before it starts",
		"2026-12-10": "from 10 December 2026 to 22 December 2026; this payment is on day 1 of 13",
		"2026-12-22": "from 10 December 2026 to 22 December 2026; this payment is on day 13 of 13",
		"2026-12-23": "from 10 December 2026 to 22 December 2026; this payment is 1 day after it ended",
	} {
		require.True(t, trip.Matters(on(day)))
		require.Equal(t, want, trip.when(on(day)))
	}
	require.False(t, trip.Matters(on("2027-06-01")))
	require.False(t, trip.Matters(on("2025-12-15")))
	require.True(t, Event{Text: "saving for a car"}.Matters(on("2030-01-01")))
}

// scripted answers in turn and keeps the prompts.
type scripted struct {
	replies []string
	asked   []string
	schemas []string
	hide    func(string) string
}

func (s *scripted) AskJSON(_ context.Context, _, user string, schema json.RawMessage) (string, error) {
	s.asked, s.schemas = append(s.asked, user), append(s.schemas, string(schema))
	return s.replies[min(len(s.asked), len(s.replies))-1], nil
}

func (s *scripted) Hide(texts []string) ([]string, func(string) string) {
	if s.hide == nil {
		return texts, func(a string) string { return a }
	}
	out := make([]string, len(texts))
	for i, text := range texts {
		out[i] = s.hide(text)
	}
	return out, func(a string) string { return strings.ReplaceAll(a, "[hidden]", "japan") }
}

func (s *scripted) CategoryText(text string) string { return text }

func find(t *testing.T, id string) Case {
	t.Helper()
	cases, err := Cases()
	require.NoError(t, err)
	i := slices.IndexFunc(cases, func(c Case) bool { return c.ID == id })
	require.GreaterOrEqual(t, i, 0, id)
	return cases[i]
}

func file(c Case, name string, more string) string {
	return fmt.Sprintf(`{"thinking":"because","action":"file","category":%d%s}`, number(c, name), more)
}

func number(c Case, name string) int {
	for i, o := range c.Situation.Categories {
		if o.Name == name {
			return i + 1
		}
	}
	return 0
}

func TestItLooksThingsUpThenFiles(t *testing.T) {
	c := find(t, "look-it-up")
	m := &scripted{replies: []string{
		`{"action":"look_up","search_in":"payments","search_for":"SKD"}`,
		file(c, "Education", `,"teaches":"usual"`),
	}}
	got, err := Run(context.Background(), m, c, c.Situation)
	require.NoError(t, err)
	require.Equal(t, "Education", got.CategoryName)
	require.Len(t, got.Lookups[0].Found, 2)
	require.Contains(t, m.asked[1], fmt.Sprintf("- 3 July 2026, 3200.00: Guitar class (SKD), category %d", number(c, "Education")))
	require.Empty(t, c.Want.Wrong(got))
}

func TestItCantLookForever(t *testing.T) {
	c := find(t, "trip-food")
	replies := []string{}
	for i := range 3 {
		replies = append(replies, fmt.Sprintf(`{"action":"look_up","search_in":"payments","search_for":"try %d"}`, i))
	}
	m := &scripted{replies: append(replies, `{"action":"look_up","search_in":"payments","search_for":"again"}`)}
	_, err := Run(context.Background(), m, c, c.Situation)
	require.True(t, errs.HasCode(err, errs.CodeInvalidArgument))
	require.Contains(t, m.schemas[0], "look_up")
	require.NotContains(t, m.schemas[3], "look_up")
	require.Less(t, len(m.asked), 8)
}

func TestWhatItMayNotDo(t *testing.T) {
	c := find(t, "trip-food")
	m := &scripted{replies: []string{`{"action":"file","category":99}`, file(c, "Travel", `,"event":1,"teaches":"only_this","tags":["#japan","Japan","office","spaceship"]`)}}
	got, err := Run(context.Background(), m, c, c.Situation)
	require.NoError(t, err)
	require.Contains(t, m.asked[1], "couldn't be used", "a category the budget doesn't have")
	require.Equal(t, []Tag{{Name: "Japan", New: true}, {Name: "Office"}}, got.Tags, "a tag is the budget's, or from the event")
	require.Equal(t, "trip to japan 10/12 to 22/12 2026", got.Event)
	require.True(t, got.OnlyThis)
}

func TestEveryWordOfTheirsCanBeHidden(t *testing.T) {
	c := find(t, "trip-over")
	s := c.Situation
	s.Meanings, s.Purchases = []string{"zebra means lab"}, []Fact{{Text: "zebra lamp", Day: s.Payment.Day}}
	s.Payment.PaidBy, s.Payment.Place, s.Tags = "zebra", "zebra town", []string{"zebra tag"}
	m := &scripted{hide: func(string) string { return "[hidden]" }, replies: []string{
		`{"action":"look_up","search_in":"payments","search_for":"[hidden]"}`, file(c, "Dining Out", `,"tags":["[hidden]"]`),
	}}
	got, err := Run(context.Background(), m, finder{{Text: "zebra shop", Day: s.Payment.Day, Tags: []string{"zebra"}}}, s)
	require.NoError(t, err)
	for _, prompt := range m.asked {
		for _, secret := range []string{"zebra", "japan", "mcdonald", "pune"} {
			require.NotContains(t, strings.ToLower(prompt), secret)
		}
	}
	require.Contains(t, m.asked[0], "about: trip")
	require.Equal(t, "japan", got.Lookups[0].For, "its words are put back before they are used")
	require.Equal(t, []Tag{{Name: "Japan", New: true}}, got.Tags)
}

type finder []Fact

func (f finder) Find(context.Context, string, string) ([]Fact, error) { return f, nil }

func TestTheCasesAreFair(t *testing.T) {
	cases, err := Cases()
	require.NoError(t, err)
	require.Len(t, cases, 20)
	seen := map[string]bool{}
	travel, usual := 0, 0
	for _, c := range cases {
		require.False(t, seen[c.ID], c.ID)
		seen[c.ID] = true
		require.NotEmpty(t, c.Want.Category, c.ID)
		// A model that always says the trip, or never does, must not do well.
		if len(c.Want.Wrong(Decision{CategoryName: "Travel", Tags: []Tag{{Name: "Japan"}}, OnlyThis: true})) == 0 {
			travel++
		}
		if s := c.Situation; s.Usual != nil {
			for _, o := range s.Categories {
				if o.ID == *s.Usual && len(c.Want.Wrong(Decision{CategoryName: o.Name})) == 0 {
					usual++
				}
			}
		}
	}
	require.LessOrEqual(t, travel, 6)
	require.LessOrEqual(t, usual, 6)
	require.True(t, find(t, "trip-subscription").Situation.Repeats)
	require.False(t, find(t, "trip-food").Situation.Repeats)
}

func TestNothingToWeigh(t *testing.T) {
	s := find(t, "trip-subscription").Situation
	require.True(t, s.NeedsThought())
	s.Events = nil
	require.False(t, s.NeedsThought())
	s.Usual = nil
	require.True(t, s.NeedsThought())
}
