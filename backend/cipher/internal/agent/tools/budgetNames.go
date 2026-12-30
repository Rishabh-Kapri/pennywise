package tools

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

const (
	// maxListedTags and maxDescription keep the list short however much the user
	// has written. Payees are left to find: there are hundreds.
	maxListedTags  = 40
	maxDescription = 120
)

// NamesInBudget lists the user's accounts, categories with what they are for,
// and tags, for the end of a prompt. They are the real names: only for the
// user's own chat, with a model on their own server.
func (t *BudgetTools) NamesInBudget(ctx context.Context) (string, error) {
	budgetID, err := utils.BudgetIDFromContext(ctx)
	if err != nil {
		return "", err
	}
	all, err := t.deps.Data.Names(ctx, budgetID)
	if err != nil {
		return "", err
	}
	n := newNames(all, Viewer{Owner: true})
	var accounts, groups, tags []string
	inGroup := map[uuid.UUID][]string{}
	for _, item := range all {
		if item.Deleted || item.Hidden || item.System {
			continue
		}
		name := oneLine(n.name(&item.ID))
		switch item.Kind {
		case model.NamedAccount:
			accounts = append(accounts, fmt.Sprintf("%s (%s)", name, accountType(item.Type)))
		case model.NamedCategory:
			if item.ParentID == nil {
				continue
			}
			if about := oneLine(item.Description); about != "" {
				name += " (" + clip(about, maxDescription) + ")"
			}
			inGroup[*item.ParentID] = append(inGroup[*item.ParentID], name)
		case model.NamedTag:
			if len(tags) < maxListedTags {
				tags = append(tags, name)
			}
		}
	}
	for _, item := range all {
		if names := inGroup[item.ID]; item.Kind == model.NamedGroup && !item.Deleted && !item.Hidden && !item.System && len(names) > 0 {
			groups = append(groups, "- "+oneLine(n.name(&item.ID))+": "+strings.Join(names, "; "))
		}
	}
	var out strings.Builder
	if len(accounts) > 0 {
		out.WriteString("\nAccounts: " + strings.Join(accounts, "; "))
	}
	if len(groups) > 0 {
		out.WriteString("\nCategories by group, with what the user puts in them:\n" + strings.Join(groups, "\n"))
	}
	if len(tags) > 0 {
		out.WriteString("\nTags: " + strings.Join(tags, "; "))
	}
	if out.Len() == 0 {
		return "", nil
	}
	return "## Names in this budget" + out.String(), nil
}

func oneLine(text string) string { return strings.Join(strings.Fields(text), " ") }
