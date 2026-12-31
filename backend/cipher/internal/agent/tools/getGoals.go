package tools

import "context"

type goalsAnswer struct {
	Needed float64   `json:"all_goals_need_per_month"`
	Leaves float64   `json:"income_leaves_per_month"`
	Goals  []goalRow `json:"goals"`
}

type goalRow struct {
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Deadline string `json:"deadline,omitempty"`
	OnTrack  bool   `json:"on_track"`
	Done     bool   `json:"done,omitempty"`
	// ReachedBy is empty when the present pace never gets there.
	ReachedBy string     `json:"reached_by,omitempty"`
	Amounts   *goalMoney `json:"amounts,omitempty"`
	Covered   float64    `json:"months_covered,omitempty"`
	Wanted    int        `json:"months_wanted,omitempty"`
	// Where its money is, in the user's own chat only.
	Accounts   []string `json:"accounts,omitempty"`
	Categories []string `json:"categories,omitempty"`
}

type goalMoney struct {
	Target    float64 `json:"target"`
	Saved     float64 `json:"saved"`
	Spent     float64 `json:"spent,omitempty"`
	Remaining float64 `json:"remaining"`
	Needed    float64 `json:"needed_per_month"`
	Planned   float64 `json:"planned_per_month"`
	// Added is what this month put in so far.
	Added float64 `json:"added_this_month"`
	// Suggested is given only when no category is linked to plan with.
	Suggested float64 `json:"suggested_per_month,omitempty"`
}

var goalsTool = define("get_goals", "Goals",
	"The user's goals: an emergency fund, paying off a loan by a date, or saving to spend. Saved is the money in the accounts and categories linked to it. For each, how far it is, what each month until the deadline has to add, what is planned now, and the month it is reached at that pace; no reached_by means never. For a loan, target and remaining are what is owed, and the monthly amounts are on top of the EMI. income_leaves_per_month is what expected income leaves for goals after everything else.",
	nil, getGoals)

func getGoals(ctx context.Context, r *request, _ struct{}) (any, error) {
	list, err := r.API.Goals(ctx)
	if err != nil {
		return nil, err
	}
	out := goalsAnswer{Needed: money(list.Asks), Leaves: money(list.Leaves), Goals: []goalRow{}}
	for _, g := range list.Goals {
		row := goalRow{Name: r.names.text("Goal", g.Name), Kind: g.Kind, Deadline: g.Deadline, OnTrack: g.OnTrack, Done: g.Done,
			ReachedBy: g.Projected, Covered: g.Covered, Wanted: g.Months}
		// A loan goal's amounts, or those of a goal that holds accounts, tell an
		// account's balance.
		if !r.totalsOnly || g.Kind != "loan" && len(g.Accounts) == 0 {
			row.Amounts = &goalMoney{Target: money(g.Target), Saved: money(g.Saved), Spent: money(g.Spent), Remaining: money(g.Remaining),
				Needed: money(g.Monthly), Planned: money(g.Planned), Added: money(g.Added), Suggested: money(g.Suggested)}
		}
		if r.names.viewer.Owner {
			for _, a := range g.Accounts {
				row.Accounts = append(row.Accounts, r.names.name(&a.AccountID))
			}
			for _, f := range g.Funds {
				row.Categories = append(row.Categories, r.names.name(&f.CategoryID))
			}
		}
		out.Goals = append(out.Goals, row)
	}
	return out, nil
}
