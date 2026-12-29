package tools

import (
	"cmp"
	"context"
	"strings"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

// maxCauses is how many payments behind a shortfall are listed.
const maxCauses = 5

type forecastInput struct {
	Days     int  `json:"days,omitempty" jsonschema:"how many days ahead: 30, 60 or 90; 30 if left out"`
	Everyday bool `json:"count_everyday_spending,omitempty" jsonschema:"true also takes off usual day-to-day spending; the app leaves it out unless asked"`
}

type forecast struct {
	Period      period            `json:"period"`
	ExpectedIn  float64           `json:"expected_in"`
	ExpectedOut float64           `json:"expected_out"`
	Everyday    everydaySpending  `json:"everyday_spending"`
	All         cashAhead         `json:"all_bank_accounts"`
	ShortCount  int               `json:"accounts_below_minimum"`
	Accounts    []accountForecast `json:"accounts,omitempty"`
	Spare       float64           `json:"spare_cash"`
	Notes       []string          `json:"left_out,omitempty"`
}

type everydaySpending struct {
	PerDay  float64 `json:"per_day"`
	Counted bool    `json:"counted"`
}

type cashAhead struct {
	Now      float64 `json:"balance_now"`
	End      float64 `json:"balance_at_end"`
	Lowest   float64 `json:"lowest"`
	LowestOn string  `json:"lowest_on"`
}

type accountForecast struct {
	Name string `json:"name"`
	cashAhead
	Minimum float64    `json:"minimum"`
	Short   *shortfall `json:"below_minimum,omitempty"`
}

type shortfall struct {
	From       string        `json:"from"`
	Amount     float64       `json:"amount"`
	NextIncome string        `json:"next_money_in,omitempty"`
	Causes     []causeRow    `json:"largest_payments"`
	Transfer   *transferIdea `json:"transfer_that_covers_it,omitempty"`
}

type causeRow struct {
	Date   string  `json:"date"`
	Name   string  `json:"name"`
	Amount float64 `json:"amount"`
}

type transferIdea struct {
	From   string  `json:"from"`
	Amount float64 `json:"amount"`
	By     string  `json:"by"`
}

var forecastTool = define("get_forecast", "Forecast",
	"Bank balances over the next 30, 60 or 90 days, from what is known to be due and income that usually comes: how low each account goes, when one falls below the minimum the user set for it, the payments behind that and a transfer that would cover it. Below the minimum is not out of money: say so, and use lowest to tell whether an account goes below zero. An estimate, not a promise. Spare cash is what is left after bills, minimums and money already assigned to categories.",
	nil, getForecast)

func getForecast(ctx context.Context, r *request, in forecastInput) (any, error) {
	days := cmp.Or(in.Days, 30)
	if days != 30 && days != 60 && days != 90 {
		return nil, wrong("days must be 30, 60 or 90.")
	}
	f, err := r.API.Forecast(ctx, days, in.Everyday)
	if err != nil {
		return nil, err
	}
	out := forecast{Period: period{f.From, f.Until}, Everyday: everydaySpending{money(f.EverydayPerDay), f.Everyday}, Spare: money(f.Idle.Amount)}
	for _, i := range f.Items {
		switch {
		case i.ToAccountID != nil: // between the user's own accounts
		case i.Amount > 0:
			out.ExpectedIn += i.Amount
		default:
			out.ExpectedOut -= i.Amount
		}
	}
	out.ExpectedIn, out.ExpectedOut = money(out.ExpectedIn), money(out.ExpectedOut)

	var together []float64
	for _, a := range f.Accounts {
		if len(a.Balances) == 0 {
			continue
		}
		if together == nil {
			together = make([]float64, len(a.Balances))
		}
		for d := range min(len(together), len(a.Balances)) {
			together[d] += a.Balances[d]
		}
		out.All.Now += a.Balance
		row := accountForecast{Name: r.names.name(&a.ID), Minimum: money(a.Minimum),
			cashAhead: cashAhead{money(a.Balance), money(a.Balances[len(a.Balances)-1]), money(a.Lowest), a.LowestOn}}
		if s := a.Short; s != nil {
			out.ShortCount++
			row.Short = &shortfall{From: s.Date, Amount: money(s.Amount), NextIncome: s.NextIncome, Causes: []causeRow{}}
			for _, i := range s.Items[:min(len(s.Items), maxCauses)] { // largest first
				row.Short.Causes = append(row.Short.Causes, causeRow{i.Date, r.names.planItem(i), money(-i.Amount)})
			}
			if t := s.Transfer; t != nil {
				row.Short.Transfer = &transferIdea{r.names.name(&t.FromID), money(t.Amount), t.By}
			}
		}
		out.Accounts = append(out.Accounts, row)
	}
	out.All.Now = money(out.All.Now)
	from, _ := out.Period.times()
	for d, balance := range together {
		if d == 0 || balance < out.All.Lowest {
			out.All.Lowest, out.All.LowestOn = balance, from.AddDate(0, 0, d).Format(time.DateOnly)
		}
		out.All.End = money(balance)
	}
	out.All.Lowest = money(out.All.Lowest)
	if r.totalsOnly {
		out.Accounts = nil
	}
	out.Notes = r.forecastNotes(f.Notes)
	return out, nil
}

// forecastNotes keeps the API's notes on what it couldn't count. One about a
// card starts with the card's name, so the name is swapped for its label. Any
// other wording is dropped: it may hold a name.
func (r *request) forecastNotes(notes []string) []string {
	var out []string
	for _, note := range notes {
		if rest, ok := strings.CutPrefix(note, "Left out: "); ok {
			out = append(out, rest)
			continue
		}
		if r.totalsOnly {
			continue
		}
		for _, item := range r.names.all {
			if rest, ok := strings.CutPrefix(note, item.Name+" owes "); ok && item.Kind == model.NamedAccount && !item.Deleted {
				out = append(out, r.names.name(&item.ID)+" owes "+rest)
				break
			}
		}
	}
	return out
}
