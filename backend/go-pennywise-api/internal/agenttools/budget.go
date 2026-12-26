package agenttools

import (
	"context"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
)

type budgetInput struct {
	Month      string   `json:"month,omitempty" jsonschema:"YYYY-MM; this month if left out"`
	Categories []string `json:"categories,omitempty" jsonschema:"names or ids of categories or category groups; all if left out"`
}

type budgetMonth struct {
	Month         string  `json:"month"`
	ReadyToAssign float64 `json:"ready_to_assign_now"`
	budgetAmounts
	Groups []budgetGroup `json:"groups"`
}

type budgetAmounts struct {
	Assigned  float64 `json:"assigned"`
	Activity  float64 `json:"activity"`
	Available float64 `json:"available"`
}

func (a *budgetAmounts) add(b budgetAmounts) {
	a.Assigned, a.Activity, a.Available = money(a.Assigned+b.Assigned), money(a.Activity+b.Activity), money(a.Available+b.Available)
}

type budgetGroup struct {
	Name string `json:"name"`
	budgetAmounts
	Categories []budgetCategory `json:"categories"`
}

type budgetCategory struct {
	Name string `json:"name"`
	budgetAmounts
}

var budgetTool = define("get_budget", "Budget for a month",
	"What was assigned to each category in a month, its activity (negative when money was spent) and what is still available. Available carries over from month to month, and below zero means overspent.",
	nil, getBudget)

func getBudget(ctx context.Context, r *request, in budgetInput) (any, error) {
	month := r.today.Format("2006-01")
	if in.Month != "" {
		if _, err := time.Parse("2006-01", in.Month); err != nil {
			return nil, wrong("month must look like 2026-04.")
		}
		month = in.Month
	}
	ids, err := r.names.categories(in.Categories)
	if err != nil {
		return nil, err
	}
	wanted := map[uuid.UUID]bool{}
	for _, id := range ids {
		wanted[id] = true
	}
	out := budgetMonth{Month: month, Groups: []budgetGroup{}}
	if out.ReadyToAssign, err = r.Ready.GetInflowBalance(ctx, r.budgetID); err != nil {
		return nil, err
	}
	out.ReadyToAssign = money(out.ReadyToAssign)
	groups, err := r.Budget.GetAll(ctx, month)
	if err != nil {
		return nil, err
	}
	for _, g := range groups {
		// Hidden categories are gathered in a group of their own: left out
		// unless asked for by name.
		if !shown(g) && (g.IsSystem || len(wanted) == 0) {
			continue
		}
		group := budgetGroup{Name: r.groupName(g)}
		for _, c := range g.Categories {
			if len(wanted) > 0 && !wanted[c.ID] {
				continue
			}
			row := budgetCategory{r.names.name(&c.ID), budgetAmounts{money(c.Budgeted[month]), money(c.Activity[month]), money(c.Balance[month])}}
			group.Categories = append(group.Categories, row)
			group.add(row.budgetAmounts)
		}
		if len(group.Categories) == 0 {
			continue
		}
		out.Groups = append(out.Groups, group)
		out.add(group.budgetAmounts)
	}
	return out, nil
}

func (r *request) groupName(g model.CategoryGroup) string {
	if g.ID == uuid.Nil {
		return "Hidden"
	}
	return r.names.name(&g.ID)
}
