// Package categorymatch is how a prediction prompt lists the budget's categories
// (PromptList) and how the category a model named resolves to one of them
// (Match). Both prediction flows (service and adapters/llm) use it.
package categorymatch

import (
	"context"
	"strings"
	"unicode"

	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
)

// Trigram thresholds for a category name the model got almost right.
//
// pg_trgm treats emoji and punctuation as word separators and folds case, so
// the common near-misses score at or near the top of the range while invented
// names score far below the floor. Measured against the real category list:
// a suggested "Dining Out/Entertainment" scores 1.00 against the stored
// emoji-prefixed name (next best 0.07), lowercase "groceries" scores 1.00
// (next 0.08), and "Uncategorized" -- a name no budget has a category for --
// tops out at 0.10.
//
// The margin guards the other failure mode: sibling categories that differ by a
// suffix both score well against a truncated name -- "Travel" scores exactly
// 0.70 against both "Travel - ST" and "Travel - LT". Picking the higher one
// would silently miscategorize, so when the top two are that close no answer
// beats a coin flip.
const (
	minScore  = 0.45
	minMargin = 0.10
)

// Kind says how a name was matched.
type Kind string

const (
	Exact Kind = "exact"
	Fuzzy Kind = "fuzzy"
)

// Result is the budget's category for a suggested name.
type Result struct {
	ID    uuid.UUID
	Name  string
	Kind  Kind
	Score float64 // 1 for an exact match
}

// Match returns the category in categories named suggested, else the closest
// one by trigram similarity. ok is false when nothing is close enough or the
// two best are too close to call.
//
// Before trigrams it tries the name as a prompt shows it: without the emoji
// (CleanName), in any case, and with a copied "Name: description" line cut
// back to the name.
func Match(
	ctx context.Context,
	repo repository.CategoryRepository,
	budgetID uuid.UUID,
	categories []sharedModel.CategorySimplified,
	suggested string,
) (result Result, ok bool, err error) {
	suggested = strings.TrimSpace(suggested)
	if suggested == "" {
		return Result{}, false, nil
	}
	for _, c := range categories {
		if c.Name == suggested {
			return Result{ID: c.ID, Name: c.Name, Kind: Exact, Score: 1}, true, nil
		}
	}

	names := []string{suggested}
	if name, _, cut := strings.Cut(suggested, ":"); cut && strings.TrimSpace(name) != "" {
		names = append(names, strings.TrimSpace(name))
	}
	for _, name := range names {
		if c, found := sameName(categories, name); found {
			return Result{ID: c.ID, Name: c.Name, Kind: Exact, Score: 1}, true, nil
		}
	}

	// Local models routinely return a category that is right but not
	// byte-identical: dropping the emoji prefix, changing case or spacing.
	// A copied description would drag the score down, so the name alone goes
	// to the trigram search when there is one.
	matches, err := repo.FindClosestSimplified(ctx, budgetID, names[len(names)-1], 2)
	if err != nil {
		return Result{}, false, err
	}
	if len(matches) == 0 || matches[0].Score < minScore {
		return Result{}, false, nil
	}
	if len(matches) > 1 && matches[0].Score-matches[1].Score < minMargin {
		return Result{}, false, nil
	}
	best := matches[0]
	return Result{ID: best.ID, Name: best.Name, Kind: Fuzzy, Score: best.Score}, true, nil
}

// sameName finds the one category whose name is name once both are cleaned
// (CleanName) and case is ignored. Two categories that clean to the same name
// can't be told apart, so neither is returned.
func sameName(categories []sharedModel.CategorySimplified, name string) (sharedModel.CategorySimplified, bool) {
	key := nameKey(name)
	var (
		found sharedModel.CategorySimplified
		count int
	)
	for _, c := range categories {
		if key != "" && nameKey(c.Name) == key {
			found = c
			count++
		}
	}
	return found, count == 1
}

func nameKey(name string) string {
	return strings.ToLower(CleanName(name))
}

// CleanName is a category name without the emoji or symbols around it, with
// its spacing tidied: "✈️ Travel - LT" is "Travel - LT". A name that is only
// symbols cleans to "".
func CleanName(name string) string {
	isWord := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }
	name = strings.TrimLeftFunc(name, func(r rune) bool { return !isWord(r) })
	// A closing bracket stays: "Purchases (Accessories, etc)".
	name = strings.TrimRightFunc(name, func(r rune) bool { return !isWord(r) && !unicode.IsPunct(r) })
	return strings.Join(strings.Fields(name), " ")
}

// PromptNames maps each category's name to how a prompt shows it (PromptList).
func PromptNames(categories []sharedModel.CategorySimplified) map[string]string {
	cleaned := make(map[string]int, len(categories))
	for _, c := range categories {
		cleaned[nameKey(c.Name)]++
	}
	names := make(map[string]string, len(categories))
	for _, c := range categories {
		name := CleanName(c.Name)
		if name == "" || cleaned[nameKey(c.Name)] > 1 {
			name = c.Name
		}
		names[c.Name] = name
	}
	return names
}

// PromptList renders a budget's categories for a prediction prompt's
// {categories} placeholder: one per line, "- Name: what belongs in it", or just
// "- Name" when it has no description. Names are shown cleaned (CleanName),
// unless two would read the same, and Match maps a cleaned name back. A
// description is guidance for choosing; the model still answers with the name
// alone.
func PromptList(categories []sharedModel.CategorySimplified) string {
	names := PromptNames(categories)
	lines := make([]string, 0, len(categories))
	for _, c := range categories {
		name := names[c.Name]
		desc := strings.Join(strings.Fields(c.Description), " ")
		if desc == "" {
			lines = append(lines, "- "+name)
			continue
		}
		lines = append(lines, "- "+name+": "+desc)
	}
	return strings.Join(lines, "\n")
}
