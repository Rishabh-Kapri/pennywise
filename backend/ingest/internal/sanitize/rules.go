package sanitize

import (
	"regexp"
	"strings"

	"github.com/andybalholm/cascadia"
	"golang.org/x/net/html"
)

// Do not send partially filtered HTML to the pipeline if a sender exhausts
// the parsing or matching budget. The caller can use the plain-text copy.
const (
	maxCSSDepth      = 16
	maxSelectorBytes = 1024
	maxCSSBytes      = 2 << 20
	maxMatchWork     = 16 << 20
)

type sheet struct {
	// Index by a required class, id or tag on the target. Only selectors
	// without such a key need to be tried on every element.
	rules              map[string][]rule
	bytes, work, order int
}

type rule struct {
	parts        []compound
	specificity  cascadia.Specificity
	order        int
	declarations []declaration
	cost         int
}

type compound struct {
	selector   cascadia.Sel
	combinator byte
}

func stylesheet(doc *html.Node) *sheet {
	s := &sheet{rules: make(map[string][]rule), bytes: maxCSSBytes, work: maxMatchWork}
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode || n.Data != "style" || !mediaApplies(attr(n, "media")) {
			continue
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			s.bytes -= len(child.Data)
			if s.bytes < 0 {
				s.work = -1
				return s
			}
			s.block(cssComments.ReplaceAllString(child.Data, " "), "", 0, true)
			if s.work < 0 {
				return s
			}
		}
	}
	return s
}

// cutCSS ignores separators inside quoted strings, attributes and functions.
// In particular, a brace in content or a semicolon in a data URL isn't syntax.
func cutCSS(css, separators string) (string, byte, string) {
	var quote byte
	depth := 0
	for i := 0; i < len(css); i++ {
		c := css[i]
		switch {
		case c == '\\':
			i++
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '(' || c == '[':
			depth++
		case depth > 0 && (c == ')' || c == ']'):
			depth--
		case depth == 0 && strings.IndexByte(separators, c) >= 0:
			return strings.TrimSpace(css[:i]), c, css[i+1:]
		}
	}
	return strings.TrimSpace(css), 0, ""
}

// block consumes one CSS block, returning the unconsumed suffix. Descending
// into @media and nested style rules never rescans the contents of the block.
func (s *sheet) block(css, parent string, depth int, active bool) string {
	if depth > maxCSSDepth {
		s.work = -1
		return ""
	}
	var decls []declaration
	for s.work >= 0 {
		part, delim, rest := cutCSS(css, "{};")
		css = rest
		if delim != '{' && active && parent != "" {
			decls = appendDeclarations(decls, part)
		}
		if delim == ';' {
			continue
		}
		if len(decls) > 0 {
			s.add(parent, decls)
			decls = nil
		}
		if delim != '{' {
			return css
		}
		next, apply := parent, active
		if strings.HasPrefix(part, "@") {
			name, condition := part, ""
			if i := strings.IndexAny(part, "( \t\r\n\f"); i >= 0 {
				name, condition = part[:i], strings.TrimSpace(part[i:])
			}
			switch strings.ToLower(name) {
			case "@media":
				apply = active && mediaApplies(condition)
			case "@supports":
				apply = active && !strings.HasPrefix(strings.ToLower(condition), "not")
			case "@layer":
			default:
				apply = false
			}
		} else if active {
			next = part
			if parent != "" {
				// A nested selector is relative to its parent, with an
				// implicit descendant combinator when & isn't spelled out.
				if len(parent)+len(part) > maxSelectorBytes || strings.Count(part, "&") > 1 {
					s.work = -1
					return ""
				}
				if strings.Contains(parent, ",") {
					parent = ":is(" + parent + ")"
				}
				if strings.Contains(part, "&") {
					next = strings.Replace(part, "&", parent, 1)
				} else {
					next = parent + " " + part
				}
			}
		}
		css = s.block(css, next, depth+1, apply)
	}
	return ""
}

var (
	targetKey    = regexp.MustCompile(`^[.#]?[a-zA-Z0-9_-]+`)
	alternatives = regexp.MustCompile(`(?i):(is|where)\(([^()]*)\)`)
	commaSpace   = regexp.MustCompile(`\s*,\s*`)
	// Cascadia's nonstandard text and subtree searches can walk arbitrary
	// parts of the message inside a single match. Never run those on mail.
	subtreeSearch = regexp.MustCompile(`(?i):(has|contains|matches)`)
)

func (s *sheet) add(group string, decls []declaration) {
	cost := 0
	for _, d := range decls {
		cost += len(d.value) + 8
	}
	for group != "" && s.work >= 0 {
		var selector string
		selector, _, group = cutCSS(group, ",")
		s.work -= len(selector) + 32
		if len(selector) > maxSelectorBytes {
			s.work = -1
			return
		}
		if selector == "" || subtreeSearch.MatchString(selector) {
			continue
		}
		s.order++
		r := rule{order: s.order, declarations: decls, cost: cost}
		key, ok := r.compile(selector)
		if ok {
			s.rules[key] = append(s.rules[key], r)
		}
	}
}

// Let Cascadia parse individual compounds. Match the combinators here so
// descendant chains and sibling searches cannot backtrack without a limit.
func (r *rule) compile(selector string) (string, bool) {
	var key string
	var combinator byte
	for selector != "" {
		part, sep, rest := cutCSS(selector, " \t\r\n\f>+~")
		selector = strings.TrimSpace(rest)
		if part == "" {
			return "", false
		}
		key = targetKey.FindString(part)
		if strings.Contains(part, "\\") || len(key) < len(part) && part[len(key)] >= 128 {
			key = ""
		}
		if !strings.HasPrefix(key, ".") && !strings.HasPrefix(key, "#") {
			key = strings.ToLower(key)
		}
		if strings.Contains(part, "(") {
			// Cascadia supports :not(selector-list). Double negation
			// matches any member, including commas inside :is and :where.
			part = commaSpace.ReplaceAllString(part, ",")
			part = alternatives.ReplaceAllString(part, `:not(:not($2))`)
			if strings.ContainsAny(part, " \t\r\n\f>+~") {
				return "", false
			}
		}
		sel, err := cascadia.Parse(part)
		if err != nil {
			return "", false
		}
		r.specificity = r.specificity.Add(sel.Specificity())
		r.parts = append(r.parts, compound{sel, combinator})
		if sep != 0 && !strings.ContainsRune(">+~", rune(sep)) {
			sep = ' '
			if selector != "" && strings.ContainsRune(">+~", rune(selector[0])) {
				sep, selector = selector[0], strings.TrimSpace(selector[1:])
			}
		}
		combinator = sep
	}
	return key, combinator == 0
}

func (s *sheet) matches(parts []compound, n *html.Node) bool {
	if n == nil || s.work < 0 {
		return false
	}
	last := parts[len(parts)-1]
	s.work -= 16 + len(n.Attr)
	if !last.selector.Match(n) {
		return false
	}
	if len(parts) == 1 {
		return true
	}
	rest := parts[:len(parts)-1]
	switch last.combinator {
	case '>':
		return s.matches(rest, n.Parent)
	case ' ':
		for p := n.Parent; p != nil && s.work >= 0; p = p.Parent {
			if s.matches(rest, p) {
				return true
			}
		}
	case '+', '~':
		for p := n.PrevSibling; p != nil && s.work >= 0; p = p.PrevSibling {
			s.work--
			if p.Type == html.ElementNode {
				if s.matches(rest, p) {
					return true
				}
				if last.combinator == '+' {
					break
				}
			}
		}
	}
	return false
}

func (s *sheet) properties(n *html.Node) map[string]declaration {
	won := map[string]declaration{}
	apply := func(decls []declaration, specificity cascadia.Specificity, order int) {
		for _, d := range decls {
			prev := won[d.prop]
			if prev.important && !d.important {
				continue
			}
			if d.important == prev.important && (specificity.Less(prev.specificity) || specificity == prev.specificity && order < prev.order) {
				continue
			}
			d.specificity, d.order = specificity, order
			won[d.prop] = d
		}
	}
	try := func(key string) {
		for _, r := range s.rules[key] {
			if s.work < 0 {
				return
			}
			if s.matches(r.parts, n) {
				s.work -= r.cost
				if s.work >= 0 {
					apply(r.declarations, r.specificity, r.order)
				}
			}
		}
	}
	try("")
	try(n.Data)
	if id := attr(n, "id"); id != "" {
		try("#" + id)
	}
	for _, class := range strings.Fields(attr(n, "class")) {
		try("." + class)
	}
	if inline := attr(n, "style"); inline != "" {
		apply(parseDeclarations(inline), cascadia.Specificity{maxSelectorBytes + 1, 0, 0}, s.order+1)
	}
	return won
}
