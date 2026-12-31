package decide

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"

	"github.com/google/uuid"
)

// The cases are payments of a household nobody lives in, each with where it
// belongs. They compare models, and show what a change to the prompt does. Add
// one for every mistake worth not repeating, with invented people and amounts.

//go:embed cases.json
var casesJSON []byte

// Want is where a case's payment belongs. A blank field isn't checked.
type Want struct {
	Category []string `json:"category"` // any of them
	Tag      string   `json:"tag"`
	NoTag    bool     `json:"noTag"`
	OnlyThis *bool    `json:"onlyThis"`
	// AskOk: asking is right too, since the facts fit two answers.
	AskOk bool `json:"askOk"`
}

// Case is one payment, ready to be decided.
type Case struct {
	ID        string
	Title     string
	Situation Situation
	Want      Want
	payments  []Fact
}

type day struct{ time.Time }

func (d *day) UnmarshalJSON(raw []byte) error {
	var text string
	if err := json.Unmarshal(raw, &text); err != nil {
		return err
	}
	var err error
	d.Time, err = time.Parse(time.DateOnly, text)
	return err
}

type caseFact struct {
	Text     string   `json:"text"`
	Day      day      `json:"day"`
	Amount   float64  `json:"amount"`
	Category string   `json:"category"`
	Tags     []string `json:"tags"`
}

// Cases reads them. An error is a mistake in the file.
func Cases() ([]Case, error) {
	var file struct {
		Categories []model.CategorySimplified `json:"categories"`
		Tags       []string                   `json:"tags"`
		Cases      []struct {
			ID      string `json:"id"`
			Title   string `json:"title"`
			Payment struct {
				Merchant, Currency, Clock, Channel, PaidBy, Place, Message string
				Amount                                                     float64
				MoneyIn                                                    bool
				Day                                                        day
			} `json:"payment"`
			Events   []string   `json:"events"`
			Usual    string     `json:"usual"`
			Past     []caseFact `json:"past"`
			Payments []caseFact `json:"payments"`
			Want     Want       `json:"want"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(casesJSON, &file); err != nil {
		return nil, fmt.Errorf("the made-up cases: %w", err)
	}
	for i := range file.Categories {
		file.Categories[i].ID = uuid.NewSHA1(uuid.NameSpaceOID, []byte(file.Categories[i].Name))
	}
	id := func(name string) (*uuid.UUID, error) {
		i := slices.IndexFunc(file.Categories, func(c model.CategorySimplified) bool { return c.Name == name })
		if i < 0 {
			return nil, fmt.Errorf("no made-up category %q", name)
		}
		return &file.Categories[i].ID, nil
	}
	facts := func(in []caseFact) ([]Fact, error) {
		out := make([]Fact, len(in))
		for i, f := range in {
			category, err := id(f.Category)
			if err != nil {
				return nil, err
			}
			out[i] = Fact{Text: f.Text, Day: f.Day.Time, Amount: f.Amount, CategoryID: category, Category: f.Category, Tags: f.Tags}
		}
		return out, nil
	}
	out := make([]Case, 0, len(file.Cases))
	for _, c := range file.Cases {
		p := c.Payment
		s := Situation{
			Payment: Payment{
				Merchant: p.Merchant, Amount: p.Amount, Currency: p.Currency, MoneyIn: p.MoneyIn, Day: p.Day.Time, Clock: p.Clock,
				Channel: p.Channel, PaidBy: p.PaidBy, Place: p.Place, Message: p.Message,
			},
			Events: []Event{}, Tags: file.Tags, Categories: file.Categories,
		}
		for _, text := range c.Events {
			if e := ParseEvent(text, s.Payment.Day); e.Matters(s.Payment.Day) {
				s.Events = append(s.Events, e)
			}
		}
		var err error
		if c.Usual != "" {
			if s.Usual, err = id(c.Usual); err != nil {
				return nil, err
			}
			s.UsualCategory = c.Usual
		}
		if s.Past, err = facts(c.Past); err != nil {
			return nil, err
		}
		s.Repeats = RepeatsMonthly(s.Payment, s.Past)
		made := Case{ID: c.ID, Title: c.Title, Situation: s, Want: c.Want}
		if made.payments, err = facts(c.Payments); err != nil {
			return nil, err
		}
		for _, name := range c.Want.Category {
			if _, err := id(name); err != nil {
				return nil, err
			}
		}
		out = append(out, made)
	}
	return out, nil
}

// Find looks through the case's own payments.
func (c Case) Find(_ context.Context, in, words string) ([]Fact, error) {
	found := []Fact{}
	if in != Payments {
		return found, nil
	}
	for _, f := range c.payments {
		if slices.ContainsFunc(strings.Fields(strings.ToLower(words)), func(w string) bool { return strings.Contains(strings.ToLower(f.Text), w) }) {
			found = append(found, f)
		}
	}
	return found, nil
}

// Wrong says what is wrong with d, nothing when it is right.
func (w Want) Wrong(d Decision) []string {
	wrong := []string{}
	if d.Ask != "" {
		if !w.AskOk {
			wrong = append(wrong, "it asked, though the facts settle it")
		}
		return wrong
	}
	if !slices.Contains(w.Category, d.CategoryName) {
		wrong = append(wrong, "it belongs in "+strings.Join(w.Category, " or "))
	}
	if w.Tag != "" && !slices.ContainsFunc(d.Tags, func(t Tag) bool { return strings.Contains(strings.ToLower(t.Name), w.Tag) }) {
		wrong = append(wrong, "it should be tagged "+w.Tag)
	}
	if w.NoTag && len(d.Tags) > 0 {
		wrong = append(wrong, "it should have no tag")
	}
	if w.OnlyThis != nil && *w.OnlyThis != d.OnlyThis {
		if *w.OnlyThis {
			wrong = append(wrong, "it would teach this as the payee's usual place")
		} else {
			wrong = append(wrong, "it is ordinary, but was treated as a one-off")
		}
	}
	return wrong
}
