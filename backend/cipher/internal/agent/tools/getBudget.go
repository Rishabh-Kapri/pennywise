package tools

import (
	"context"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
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
	// Rows is every category in one list, instead of inside its group: a model
	// reads that better as a table.
	Rows []budgetCategory `json:"categories,omitempty"`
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
	Categories []budgetCategory `json:"categories,omitempty"`
}

type budgetCategory struct {
	Name  string `json:"name"`
	Group string `json:"group,omitempty"`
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
	groups, err := r.budgetGroups(ctx, month)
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
			row := budgetCategory{Name: r.names.name(&c.ID), budgetAmounts: budgetAmounts{money(c.Budgeted[month]), money(c.Activity[month]), money(c.Balance[month])}}
			group.Categories = append(group.Categories, row)
			group.add(row.budgetAmounts)
		}
		if len(group.Categories) == 0 {
			continue
		}
		if r.names.viewer.Owner {
			for _, c := range group.Categories {
				// Nothing in it and nothing happened: not worth a line, unless asked.
				if c.budgetAmounts != (budgetAmounts{}) || len(wanted) > 0 {
					c.Group = group.Name
					out.Rows = append(out.Rows, c)
				}
			}
			group.Categories = nil
		}
		out.Groups = append(out.Groups, group)
		out.add(group.budgetAmounts)
	}
	return out, nil
}

// budgetGroups fills in month from the last one before it: a month nobody has
// touched has no balance of its own.
func (r *request) budgetGroups(ctx context.Context, month string) ([]model.CategoryGroup, error) {
	groups, err := r.Groups.GetAll(ctx, r.budgetID)
	if err != nil {
		return nil, err
	}
	for _, g := range groups {
		for _, c := range g.Categories {
			utils.FillCarryForward(c.Balance, month)
		}
	}
	return groups, nil
}

func (r *request) groupName(g model.CategoryGroup) string {
	if g.ID == uuid.Nil {
		return "Hidden"
	}
	return r.names.name(&g.ID)
}
