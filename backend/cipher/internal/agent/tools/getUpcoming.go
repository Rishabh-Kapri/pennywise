package tools

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"
)

// upcomingDays is how far ahead the API lists bills.
const upcomingDays = 35

type upcomingInput struct {
	Days int `json:"days,omitempty" jsonschema:"how many days ahead, 1 to 35; 30 if left out"`
}

type upcoming struct {
	Period       period        `json:"period"`
	Total        float64       `json:"total_to_pay"`
	NoPayment    float64       `json:"past_due_with_no_payment_seen"`
	ToPay        []upcomingRow `json:"to_pay,omitempty"`
	BillsToCheck int           `json:"bills_the_user_must_complete,omitempty"`
	OwedTotal    float64       `json:"total_owed_to_user"`
	Owed         []owedRow     `json:"owed_to_user,omitempty"`
	LeftOut      []string      `json:"left_out,omitempty"`
}

type upcomingRow struct {
	Date    string  `json:"date"`
	Name    string  `json:"name"`
	Kind    string  `json:"kind"`
	Amount  float64 `json:"amount"`
	Minimum float64 `json:"minimum,omitempty"`
	Account string  `json:"account,omitempty"`
	Status  string  `json:"status"`
	// Estimated: the amount or date comes from the past, not from a bill.
	Estimated bool `json:"estimated,omitempty"`
	Autopay   bool `json:"autopay,omitempty"`
}

type owedRow struct {
	From     string  `json:"from"`
	Kind     string  `json:"kind"`
	Amount   float64 `json:"amount"`
	Received float64 `json:"received"`
	Due      string  `json:"due_date,omitempty"`
	Status   string  `json:"status"`
	// Found: a credit came in that may be it, and the user has to say.
	Found bool `json:"possible_payment_to_confirm,omitempty"`
}

var upcomingTool = define("get_upcoming", "Upcoming payments",
	"What has to be paid soon: bills, credit card statements, loan EMIs and repeating payments, with earlier ones no payment was seen for, which may still have been paid. Also money others owe the user. A bill charged to a credit card is listed on its own, and is not part of that card's statement yet. Tell the user what left_out says is missing from the total. For whether the money will be enough, use get_forecast.",
	nil, getUpcoming)

func getUpcoming(ctx context.Context, r *request, in upcomingInput) (any, error) {
	days := cmp.Or(in.Days, 30)
	if days < 1 || days > upcomingDays {
		return nil, wrong("days must be from 1 to %d. For longer, use get_forecast.", upcomingDays)
	}
	until := r.today.AddDate(0, 0, days).Format(time.DateOnly)
	out := upcoming{Period: period{r.today.Format(time.DateOnly), until}}
	status := func(late bool) string {
		if late {
			return "no_payment_seen"
		}
		return "upcoming"
	}
	add := func(row upcomingRow) {
		if row.Date > until || row.Amount <= 0 {
			return
		}
		out.Total += row.Amount
		if row.Status == status(true) {
			out.NoPayment += row.Amount
		}
		out.ToPay = append(out.ToPay, row)
	}

	bills, err := r.API.Bills(ctx)
	if err != nil {
		return nil, err
	}
	for _, b := range bills {
		switch {
		case b.Status != "upcoming" && b.Status != "unconfirmed":
		case b.Problem != "":
			out.BillsToCheck++
		default:
			add(upcomingRow{Date: b.DueDate, Name: r.names.text("Bill", b.Party), Kind: "bill", Amount: money(b.Amount),
				Account: r.names.name(b.AccountID), Status: status(b.Status == "unconfirmed"), Estimated: b.Estimated, Autopay: b.Autopay})
		}
	}
	cards, err := r.API.CardDues(ctx)
	if err != nil {
		return nil, err
	}
	for _, c := range cards {
		if c.Status == "paid" {
			continue
		}
		row := upcomingRow{Date: c.DueDate, Name: r.names.name(&c.AccountID) + " bill", Kind: "card", Amount: money(c.Remaining), Status: status(c.Status == "unconfirmed")}
		if c.Minimum != nil {
			row.Minimum = money(max(*c.Minimum-c.Paid, 0))
		}
		add(row)
	}
	// The forecast knows the rest: EMIs, and rules that aren't bills.
	forecastDays := 30
	if days > forecastDays {
		forecastDays = 60
	}
	forecast, err := r.API.Forecast(ctx, forecastDays, false)
	if err != nil {
		return nil, err
	}
	kinds := map[string]string{"loan": "loan", "emi": "card_emi", "rule": "repeating"}
	for _, i := range forecast.Items {
		kind := kinds[i.Kind]
		if kind == "" || i.Amount >= 0 || i.ToAccountID != nil {
			continue
		}
		add(upcomingRow{Date: i.Date, Name: r.names.planItem(i), Kind: kind, Amount: money(-i.Amount),
			Account: r.names.name(&i.AccountID), Status: status(i.Late), Estimated: i.Estimated})
	}
	// Without these the total would look complete. Late bills are listed here,
	// unlike in the forecast.
	out.LeftOut = slices.DeleteFunc(r.forecastNotes(forecast.Notes), func(note string) bool { return strings.Contains(note, " days late ") })
	slices.SortStableFunc(out.ToPay, func(a, b upcomingRow) int {
		return cmp.Or(cmp.Compare(a.Date, b.Date), cmp.Compare(b.Amount, a.Amount))
	})

	owed, err := r.API.Owed(ctx)
	if err != nil {
		return nil, err
	}
	for _, o := range owed {
		if o.Status != "waiting" && o.Status != "overdue" {
			continue
		}
		row := owedRow{From: r.names.text("Someone", o.Party), Kind: o.Kind, Amount: money(o.Amount), Received: money(o.Received), Status: o.Status,
			Found: o.Follow != nil && o.Follow.State == "found"}
		if o.DueDate != nil {
			row.Due = *o.DueDate
		}
		out.OwedTotal += o.Amount - o.Received
		out.Owed = append(out.Owed, row)
	}
	out.Total, out.NoPayment, out.OwedTotal = money(out.Total), money(out.NoPayment), money(out.OwedTotal)
	if r.totalsOnly {
		out.ToPay, out.Owed = nil, nil
	}
	return out, nil
}
