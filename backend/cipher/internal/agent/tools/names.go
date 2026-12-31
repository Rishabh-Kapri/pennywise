package tools

import (
	"cmp"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/privacy"
	"github.com/google/uuid"
)

// names turns ids into the names a viewer may see, and those names, or ids,
// back into ids.
type names struct {
	viewer Viewer
	all    []model.Named
	byID   map[uuid.UUID]model.Named
}

func newNames(all []model.Named, viewer Viewer) *names {
	n := &names{viewer: viewer, all: all, byID: make(map[uuid.UUID]model.Named, len(all))}
	for _, item := range all {
		n.byID[item.ID] = item
	}
	return n
}

var (
	accountTypes = map[string]string{"checking": "current account", "savings": "savings account", "creditCard": "credit card", "asset": "asset", "liability": "debt"}
	kindNames    = map[model.NamedKind]string{model.NamedAccount: "Account", model.NamedGroup: "Group", model.NamedCategory: "Category", model.NamedPayee: "Payee", model.NamedTag: "Tag"}
	bankRe       = regexp.MustCompile(`^[a-z]{2,12}$`)
)

func accountType(t string) string {
	if name, ok := accountTypes[t]; ok {
		return name
	}
	return "loan"
}

// alias stands for something whose name is hidden. It is the end of the id, so
// it stays the same from one call to the next.
func alias(id uuid.UUID) string {
	s := id.String()
	return s[len(s)-6:]
}

// label is the name the viewer may see. hidden says it isn't the real one.
func (n *names) label(item model.Named) (label string, hidden bool) {
	if item.System && item.Kind == model.NamedCategory {
		return "Ready to Assign", false
	}
	if item.Kind == model.NamedPayee && item.ParentID != nil {
		account, hidden := n.label(n.byID[*item.ParentID])
		return "Transfer: " + account, hidden
	}
	if n.viewer.Owner {
		return item.Name, false
	}
	if n.viewer.Privacy == model.AgentPrivacyExact {
		label = privacy.StableMask(n.viewer.AliasKey, item.Name)
		return label, label != item.Name
	}
	switch item.Kind {
	case model.NamedAccount:
		label = accountType(item.Type)
		if bankRe.MatchString(item.Bank) {
			label = strings.ToUpper(item.Bank) + " " + label
		} else {
			label = strings.ToUpper(label[:1]) + label[1:]
		}
		return label + " " + alias(item.ID), true
	case model.NamedPayee:
		if privacy.SurelyShop(item.Name) || strings.EqualFold(item.Name, "Starting Balance") {
			return item.Name, false
		}
	case model.NamedGroup, model.NamedCategory, model.NamedTag:
		safe := privacy.SafeCategory(item.Name)
		if letters(safe) == letters(item.Name) {
			return item.Name, false
		}
		if safe != "" {
			return safe + " " + alias(item.ID), true
		}
	}
	kind := kindNames[item.Kind]
	if kind == "" {
		kind = "Unknown"
	}
	return kind + " " + alias(item.ID), true
}

// letters is a name without symbols, spaces and emoji.
func letters(s string) string {
	return strings.Map(func(c rune) rune {
		if unicode.IsLetter(c) || unicode.IsDigit(c) || unicode.IsMark(c) && c != '\uFE0F' {
			return unicode.ToLower(c)
		}
		return -1
	}, s)
}

// sameName ignores case, and symbols such as the emoji people put before a name.
func sameName(a, b string) bool {
	return strings.EqualFold(a, b) || letters(a) != "" && letters(a) == letters(b)
}

// name is label for an id, "" for none.
func (n *names) name(id *uuid.UUID) string {
	if id == nil {
		return ""
	}
	label, _ := n.label(n.byID[*id])
	return label
}

var joiningWords = []string{"a", "and", "at", "by", "for", "from", "in", "my", "of", "on", "our", "the", "to", "with"}

// text is the name the viewer may see for a name that has no id, such as the
// one on a bill. kind stands in for a name nothing may be shown of.
func (n *names) text(kind, name string) string {
	if n.viewer.Owner || name == "" {
		return name
	}
	if n.viewer.Privacy == model.AgentPrivacyExact {
		return privacy.StableMask(n.viewer.AliasKey, name)
	}
	// Something in the budget has this name: call it the same here.
	for _, of := range []model.NamedKind{model.NamedPayee, model.NamedAccount} {
		for _, item := range n.all {
			if item.Kind == of && !item.Deleted && sameName(item.Name, name) {
				label, _ := n.label(item)
				return label
			}
		}
	}
	if privacy.SurelyShop(name) {
		return name
	}
	safe := privacy.SafeCategory(name)
	if safe != "" && letters(safe) == letters(name) {
		return name
	}
	if !slices.ContainsFunc(words(safe), func(w string) bool { return !slices.Contains(joiningWords, w) }) {
		safe = "" // "with" alone says nothing
	}
	// Keyed, so an agent can't check a guess against it.
	mac := hmac.New(sha256.New, n.viewer.AliasKey)
	mac.Write([]byte(letters(name)))
	return cmp.Or(safe, kind) + " " + hex.EncodeToString(mac.Sum(nil)[:3])
}

// planItem names an expected payment. The API ends some names with what they are.
func (n *names) planItem(i model.PlanItem) string {
	kind, suffix := "Payment", ""
	switch i.Kind {
	case "loan":
		kind, suffix = "Loan", " EMI"
	case "emi":
		suffix = " EMI"
	case "card":
		kind, suffix = "Card", " bill"
	case "bill":
		kind = "Bill"
	}
	name, ends := strings.CutSuffix(i.Name, suffix)
	if !ends {
		suffix = ""
	}
	return n.text(kind, name) + suffix
}

func words(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(c rune) bool { return !unicode.IsLetter(c) && !unicode.IsDigit(c) && !unicode.IsMark(c) })
}

// matches reports whether a search finds item. A hidden name is found only by a
// whole word of it, as when the user asks about someone by name: matching parts
// would let an agent spell the name out letter by letter.
func (n *names) matches(item model.Named, query string) bool {
	label, hidden := n.label(item)
	if strings.Contains(strings.ToLower(label), strings.ToLower(query)) {
		return true
	}
	if !hidden {
		return false
	}
	want, have := words(query), words(item.Name)
	for _, w := range want {
		// Digits may be an account or phone number.
		if len([]rune(w)) < 3 || strings.ContainsFunc(w, unicode.IsDigit) || !slices.Contains(have, w) {
			return false
		}
	}
	return len(want) > 0
}

// resolve turns what an agent wrote into ids, for a filter that takes kinds.
func (n *names) resolve(refs []string, kinds ...model.NamedKind) ([]model.Named, error) {
	var out []model.Named
	for _, ref := range refs {
		ref = strings.TrimSpace(ref)
		what := strings.ReplaceAll(string(kinds[0]), "_", " ")
		if id, err := uuid.Parse(ref); err == nil {
			item, ok := n.byID[id]
			if !ok || !slices.Contains(kinds, item.Kind) {
				return nil, wrong("There is no %s with the id %s.", what, id)
			}
			out = append(out, item)
			continue
		}
		var found, deleted []model.Named
		for _, item := range n.all {
			if !slices.Contains(kinds, item.Kind) {
				continue
			}
			label, _ := n.label(item)
			if !sameName(label, ref) && !sameName(item.Name, ref) {
				continue
			}
			if item.Deleted {
				deleted = append(deleted, item)
			} else {
				found = append(found, item)
			}
		}
		if len(found) == 0 {
			found = deleted
		}
		switch len(found) {
		case 0:
			if close := n.close(ref, kinds); close != "" {
				return nil, wrong("There is no %s called %q. Did you mean %s?", what, ref, close)
			}
			return nil, wrong("There is no %s called %q. Use find to look it up.", what, ref)
		case 1:
			out = append(out, found[0])
		default:
			ids := make([]string, len(found))
			for i, item := range found {
				ids[i] = string(item.Kind) + " " + item.ID.String()
			}
			return nil, wrong("%d things are called %q. Use an id instead: %s.", len(found), ref, strings.Join(ids, ", "))
		}
	}
	return out, nil
}

// unique reports whether a filter for item's kind knows it by its name.
func (n *names) unique(item model.Named) bool {
	kinds := []model.NamedKind{item.Kind}
	if item.Kind == model.NamedCategory || item.Kind == model.NamedGroup {
		kinds = []model.NamedKind{model.NamedCategory, model.NamedGroup} // see categories
	}
	label, _ := n.label(item)
	found, err := n.resolve([]string{label}, kinds...)
	return err == nil && len(found) == 1 && found[0].ID == item.ID
}

// close is up to five names a search for ref finds, as the viewer sees them.
func (n *names) close(ref string, kinds []model.NamedKind) string {
	var found []string
	for _, item := range n.all {
		if ref != "" && !item.Deleted && slices.Contains(kinds, item.Kind) && n.matches(item, ref) && len(found) < 5 {
			label, _ := n.label(item)
			found = append(found, strconv.Quote(label))
		}
	}
	return strings.Join(found, " or ")
}

func idsOf(items []model.Named) []uuid.UUID {
	var out []uuid.UUID
	for _, item := range items {
		out = append(out, item.ID)
	}
	return out
}

// categories resolves category names, and a group's name to its categories.
func (n *names) categories(refs []string) ([]uuid.UUID, error) {
	items, err := n.resolve(refs, model.NamedCategory, model.NamedGroup)
	if err != nil {
		return nil, err
	}
	var out []uuid.UUID
	for _, item := range items {
		if item.Kind == model.NamedCategory {
			out = append(out, item.ID)
			continue
		}
		before := len(out)
		for _, c := range n.all {
			if c.Kind == model.NamedCategory && c.ParentID != nil && *c.ParentID == item.ID {
				out = append(out, c.ID)
			}
		}
		if len(out) == before {
			label, _ := n.label(item)
			return nil, wrong("The group %q has no categories.", label)
		}
	}
	return out, nil
}

// ids resolves names of one kind.
func (n *names) ids(refs []string, kind model.NamedKind) ([]uuid.UUID, error) {
	items, err := n.resolve(refs, kind)
	return idsOf(items), err
}
