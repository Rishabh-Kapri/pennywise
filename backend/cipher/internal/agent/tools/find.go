package tools

import (
	"context"
	"strings"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

type findInput struct {
	Query string   `json:"query" jsonschema:"what to look for, such as part of a shop's name; a person hidden by the privacy setting is found only by a whole first or last name"`
	Kinds []string `json:"kinds,omitempty" jsonschema:"look only for these; leave out for all"`
}

type findRow struct {
	Kind  model.NamedKind `json:"kind"`
	Name  string          `json:"name"`
	ID    string          `json:"id,omitempty"`
	Group string          `json:"group,omitempty"`
	// Closed is a closed account or a hidden category.
	Closed bool `json:"closed_or_hidden,omitempty"`
}

const maxFound = 25

var findTool = define("find", "Find by name",
	"Look up accounts, categories, category groups, payees and tags by name. Use the name or id it returns in the filters of the other tools.",
	map[string][]any{"kinds": {model.NamedAccount, model.NamedGroup, model.NamedCategory, model.NamedPayee, model.NamedTag}}, find)

func find(_ context.Context, r *request, in findInput) (any, error) {
	query := strings.TrimSpace(in.Query)
	if query == "" {
		return nil, wrong("query is empty.")
	}
	kinds := map[model.NamedKind]bool{}
	for _, kind := range in.Kinds {
		if kindNames[model.NamedKind(kind)] == "" {
			return nil, wrong("There is no kind %q. Use account, category_group, category, payee or tag.", kind)
		}
		kinds[model.NamedKind(kind)] = true
	}
	out := struct {
		Matches []findRow `json:"matches"`
		More    int       `json:"more_matches,omitempty"`
	}{Matches: []findRow{}}
	for _, item := range r.names.all {
		if item.Deleted || len(kinds) > 0 && !kinds[item.Kind] || !r.names.matches(item, query) {
			continue
		}
		if len(out.Matches) == maxFound {
			out.More++
			continue
		}
		row := findRow{Kind: item.Kind, Name: r.names.name(&item.ID), ID: item.ID.String(), Closed: item.Hidden}
		if r.names.viewer.Owner && r.names.unique(item) {
			row.ID = "" // the filters take the name
		}
		if item.Kind == model.NamedCategory {
			row.Group = r.names.name(item.ParentID)
		}
		out.Matches = append(out.Matches, row)
	}
	return out, nil
}
