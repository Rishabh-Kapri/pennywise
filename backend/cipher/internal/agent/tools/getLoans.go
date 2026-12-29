package tools

import (
	"context"
	"slices"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
)

type loansInput struct {
	Loans []string `json:"loans,omitempty" jsonschema:"names or ids of loan accounts; all if left out"`
}

type loansAnswer struct {
	Count        int       `json:"open_loans"`
	Owed         float64   `json:"total_owed"`
	EMI          float64   `json:"total_emi_per_month"`
	InterestPaid float64   `json:"total_interest_paid"`
	ToSplit      int       `json:"payments_the_user_must_split,omitempty"`
	Loans        []loanRow `json:"loans,omitempty"`
}

type loanRow struct {
	Name          string  `json:"name"`
	Owed          float64 `json:"owed"`
	Original      float64 `json:"original"`
	Started       string  `json:"started"`
	Rate          float64 `json:"rate_percent,omitempty"`
	EMI           float64 `json:"emi,omitempty"`
	NextEMI       string  `json:"next_emi,omitempty"`
	PrincipalPaid float64 `json:"principal_paid"`
	InterestPaid  float64 `json:"interest_paid"`
	// Ends is the last EMI's month if nothing changes.
	Ends      string `json:"ends,omitempty"`
	NeverEnds bool   `json:"emi_does_not_cover_interest,omitempty"`
	SettledOn string `json:"settled_on,omitempty"`
}

var loansTool = define("get_loans", "Loans",
	"Each loan: what is still owed, its rate and EMI now, the next EMI date, principal and interest paid so far, and the month it ends if nothing changes. Calculated from the loan's terms and recorded payments, so the lender's figure can differ a little. While payments wait for the user to split them between loans, what is owed may be too high.",
	nil, getLoans)

func getLoans(ctx context.Context, r *request, in loansInput) (any, error) {
	if r.totalsOnly && len(in.Loans) > 0 {
		return nil, wrong("The user lets this connection see totals only, so it can't ask about one loan. Leave loans out for the total.")
	}
	wanted, err := r.names.ids(in.Loans, model.NamedAccount)
	if err != nil {
		return nil, err
	}
	histories, err := r.API.LoanHistories(ctx)
	if err != nil {
		return nil, err
	}
	details, err := r.API.LoanDetails(ctx)
	if err != nil {
		return nil, err
	}
	options, err := r.API.GoalOptions(ctx)
	if err != nil {
		return nil, err
	}
	links, err := r.API.LoanLinks(ctx)
	if err != nil {
		return nil, err
	}
	for _, id := range wanted {
		if !slices.ContainsFunc(details, func(d LoanDetail) bool { return d.AccountID == id }) {
			return nil, wrong("%q isn't a loan with its terms set up.", r.names.name(&id))
		}
	}
	history, payoff, settled := map[uuid.UUID]model.LoanHistory{}, map[uuid.UUID]string{}, map[uuid.UUID]string{}
	for _, h := range histories {
		history[h.AccountID] = h
	}
	for _, l := range options.Loans {
		payoff[l.ID] = l.Payoff
	}
	for _, s := range links.Settlements {
		settled[s.AccountID] = s.SettledOn
	}
	out := loansAnswer{}
	for _, d := range details {
		h, ok := history[d.AccountID]
		if !ok || len(wanted) > 0 && !slices.Contains(wanted, d.AccountID) {
			continue
		}
		row := loanRow{Name: r.names.name(&d.AccountID), Owed: money(h.Balance), Original: money(d.OriginalBalance), Started: d.StartDate,
			PrincipalPaid: money(h.PrincipalPaid), InterestPaid: money(h.InterestPaid), SettledOn: settled[d.AccountID]}
		out.InterestPaid += h.InterestPaid
		if row.SettledOn == "" && h.Balance >= 1 {
			quote, err := r.API.LoanQuote(ctx, d.AccountID, r.today.Format(time.DateOnly))
			if err != nil {
				return nil, err
			}
			row.Rate, row.EMI, row.NextEMI = quote.Rate, money(quote.EMI), quote.NextDue
			ends, known := payoff[d.AccountID]
			row.Ends, row.NeverEnds = ends, known && ends == ""
			out.Count++
			out.Owed += h.Balance
			out.EMI += quote.EMI
		}
		out.Loans = append(out.Loans, row)
	}
	for _, review := range links.Reviews {
		out.ToSplit += len(review.Payments)
	}
	out.Owed, out.EMI, out.InterestPaid = money(out.Owed), money(out.EMI), money(out.InterestPaid)
	if r.totalsOnly {
		out.Loans = nil
	}
	return out, nil
}
