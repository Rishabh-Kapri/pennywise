package tools

import (
	"context"
	"time"
)

const maxNetWorthMonths = 60

type netWorthInput struct {
	StartMonth string `json:"start_month,omitempty" jsonschema:"YYYY-MM; the 12 months up to end_month if left out"`
	EndMonth   string `json:"end_month,omitempty" jsonschema:"YYYY-MM; this month if left out"`
}

type netWorthAnswer struct {
	NetWorth float64       `json:"net_worth"`
	Change   float64       `json:"change"`
	Months   []netWorthRow `json:"months"`
}

type netWorthRow struct {
	Month       string  `json:"month"`
	NetWorth    float64 `json:"net_worth"`
	Assets      float64 `json:"assets"`
	Investments float64 `json:"investments_in_assets"`
	Debts       float64 `json:"debts"`
	Loans       float64 `json:"loans_in_debts"`
}

var netWorthTool = define("get_net_worth", "Net worth",
	"What the user owns less what they owe, at the end of each month, up to 60 months. The last month runs up to today. net_worth is the last month's and change is since the end of the first. Debts are positive. Investments count at the last value the user recorded.",
	nil, getNetWorth)

func getNetWorth(ctx context.Context, r *request, in netWorthInput) (any, error) {
	end, start := firstOfMonth(r.today), time.Time{}
	for _, m := range []struct {
		field, value string
		to           *time.Time
	}{{"end_month", in.EndMonth, &end}, {"start_month", in.StartMonth, &start}} {
		if m.value == "" {
			continue
		}
		var err error
		if *m.to, err = time.Parse("2006-01", m.value); err != nil {
			return nil, wrong("%s must look like 2026-04.", m.field)
		}
	}
	if start.IsZero() {
		start = end.AddDate(0, -11, 0)
	}
	switch {
	case end.After(r.today):
		return nil, wrong("end_month is in the future. For what's ahead, use get_forecast.")
	case start.After(end):
		return nil, wrong("start_month is after end_month.")
	case monthsFrom(start, end) > maxNetWorthMonths:
		return nil, wrong("Ask for at most %d months.", maxNetWorthMonths)
	}
	report, err := r.API.NetWorth(ctx, start.Format("2006-01"), end.Format("2006-01"))
	if err != nil {
		return nil, err
	}
	out := netWorthAnswer{Months: []netWorthRow{}}
	for _, m := range report.Months {
		out.Months = append(out.Months, netWorthRow{m.Month, money(m.NetWorth), money(m.Assets), money(m.Investments), money(-m.Liabilities), money(-m.Loans)})
	}
	if n := len(out.Months); n > 0 {
		out.NetWorth = out.Months[n-1].NetWorth
		out.Change = money(out.NetWorth - out.Months[0].NetWorth)
	}
	return out, nil
}
