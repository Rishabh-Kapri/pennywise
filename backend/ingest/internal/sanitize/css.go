package sanitize

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/andybalholm/cascadia"
	"golang.org/x/net/html"
)

// screenWidth is the screen an email is read as if shown on. Rules for phones
// don't apply to it, so they can't hide text on every screen.
const screenWidth = 1280

// The page's own background, until something sets another.
const white = "#ffffff"

var (
	cssComments = regexp.MustCompile(`(?s)/\*.*?\*/|<!--|-->`)
	size        = regexp.MustCompile(`^([0-9]*\.?[0-9]+)(px|pt|em|rem|%)?$`)
	mediaAnd    = regexp.MustCompile(`\band\b`)
	mediaWidth  = regexp.MustCompile(`^\(\s*(min-|max-)?(?:device-)?width\s*(:|<=|>=|<|>)\s*([0-9.]+)(px|em|rem)?\s*\)$`)
	colorTokens = regexp.MustCompile(`rgba?\([^)]*\)|[^\s]+`)
	noColor     = regexp.MustCompile(`^(none|transparent|initial|unset|inherit|scroll|(no-)?repeat(-[xy])?|[0-9.]+(px|%)?)$`)
	colorParts  = regexp.MustCompile(`[0-9.]+%?`)
)

var colorNames = map[string]string{
	"white": white, "black": "#000000", "silver": "#c0c0c0", "gray": "#808080", "grey": "#808080",
	"red": "#ff0000", "maroon": "#800000", "yellow": "#ffff00", "olive": "#808000", "lime": "#00ff00",
	"green": "#008000", "aqua": "#00ffff", "teal": "#008080", "blue": "#0000ff", "navy": "#000080",
	"fuchsia": "#ff00ff", "purple": "#800080", "transparent": "transparent",
}

// styleProps are the properties that can hide text or show it again.
var styleProps = map[string]bool{
	"display": true, "visibility": true, "opacity": true, "font": true, "font-size": true,
	"max-height": true, "max-width": true, "overflow": true, "overflow-x": true, "overflow-y": true,
	"color": true, "background": true, "background-color": true, "background-image": true,
}

type declaration struct {
	prop, value string
	important   bool
	specificity cascadia.Specificity
	order       int
}

// mediaApplies reports whether a media query holds on a desktop screen. A
// condition it can't judge doesn't hold.
func mediaApplies(query string) bool {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return true
	}
	for part := range strings.SplitSeq(query, ",") {
		part = strings.Join(strings.Fields(part), " ")
		part, negated := strings.CutPrefix(part, "not ")
		applies := true
		for _, condition := range mediaAnd.Split(strings.TrimPrefix(part, "only "), -1) {
			applies = applies && conditionHolds(strings.TrimSpace(condition))
		}
		if applies != negated {
			return true
		}
	}
	return false
}

func conditionHolds(condition string) bool {
	switch strings.ReplaceAll(condition, " ", "") {
	case "screen", "all", "(orientation:landscape)", "(color)", "(hover:hover)", "(pointer:fine)", "(prefers-color-scheme:light)":
		return true
	}
	m := mediaWidth.FindStringSubmatch(condition)
	if m == nil {
		return false
	}
	width, _ := strconv.ParseFloat(m[3], 64)
	if m[4] == "em" || m[4] == "rem" {
		width *= 16
	}
	switch m[1] + m[2] {
	case "min-:", ">=":
		return screenWidth >= width
	case "max-:", "<=":
		return screenWidth <= width
	case ">":
		return screenWidth > width
	case "<":
		return screenWidth < width
	}
	return screenWidth == width
}

// parseDeclarations returns the declarations of style that matter to
// visibility, with the shorthands spelled out.
func parseDeclarations(style string) []declaration {
	style = cssComments.ReplaceAllString(style, " ")
	var out []declaration
	for style != "" {
		var part string
		part, _, style = cutCSS(style, ";")
		out = appendDeclarations(out, part)
	}
	return out
}

var displayValue = regexp.MustCompile(`^(none|block|inline|inline-block|contents|list-item|flow-root|table|inline-table|table-(row|cell|caption|column|column-group|row-group|header-group|footer-group)|(inline-)?(flex|grid)|initial|unset|inherit|revert)$`)
var opacityValue = regexp.MustCompile(`^([0-9]*\.?[0-9]+%?|initial|unset|inherit|revert)$`)
var fontKeyword = regexp.MustCompile(`^(xx?-small|small|medium|large|xx?-large|smaller|larger|initial|unset|inherit|revert|calc\(.+\)|var\(.+\))$`)

func appendDeclarations(out []declaration, part string) []declaration {
	prop, value, ok := strings.Cut(strings.ToLower(part), ":")
	prop = strings.TrimSpace(prop)
	if !ok || !styleProps[prop] {
		return out
	}
	value, flag, marked := strings.Cut(value, "!")
	value = strings.TrimSpace(value)
	if value == "" || marked && strings.TrimSpace(flag) != "important" {
		return out
	}
	add := func(key, v string) {
		out = append(out, declaration{prop: key, value: v, important: marked})
	}
	// Ignore invalid overrides, just as a browser ignores display:foo
	// following display:none.
	switch prop {
	case "display":
		if !displayValue.MatchString(value) {
			return out
		}
	case "opacity":
		if !opacityValue.MatchString(value) {
			return out
		}
	case "visibility":
		switch value {
		case "hidden", "visible", "collapse", "inherit", "initial", "unset", "revert":
		default:
			return out
		}
	case "font-size":
		if !size.MatchString(value) && !fontKeyword.MatchString(value) {
			return out
		}
	case "font":
		for _, token := range strings.Fields(value) {
			token, _, _ = strings.Cut(token, "/")
			if m := size.FindStringSubmatch(token); m != nil && (m[2] != "" || strings.Trim(m[1], "0.") == "") {
				add("font-size", token)
				break
			}
		}
		return out
	case "background":
		image := "none"
		if strings.Contains(value, "url(") || strings.Contains(value, "gradient(") {
			image = value
		}
		add("background-color", value)
		add("background-image", image)
		return out
	case "overflow-x", "overflow-y":
		prop = "overflow"
	}
	add(prop, value)
	return out
}

// look is what an element passes on to the text and elements inside it.
type look struct {
	fontSize   float64 // px
	invisible  bool    // visibility, which a child can turn back on
	color      string  // "" when unknown: never counts as hidden
	background string  // "" when unknown
}

func (l look) hidesText() bool {
	return l.invisible || l.fontSize < 2 || l.color == "transparent" || l.color != "" && l.color == l.background
}

// style works out n's look from its parent's. hidden means nothing inside n can
// show, whatever its own style says.
func (l look) style(n *html.Node, rules *sheet) (_ look, hidden bool) {
	won := rules.properties(n)
	value := func(prop string) string { return won[prop].value }

	if value("display") == "none" {
		return l, true
	}
	if m := size.FindStringSubmatch(value("opacity")); m != nil {
		x, _ := strconv.ParseFloat(m[1], 64)
		if x < 0.05 || m[2] == "%" && x < 5 {
			return l, true
		}
	}
	if o := value("overflow"); strings.Contains(o, "hidden") || strings.Contains(o, "clip") {
		// A cell grows to fit its text whatever its maximum width.
		if isZero(value("max-height")) || isZero(value("max-width")) && n.Data != "td" && n.Data != "th" {
			return l, true
		}
	}

	switch value("visibility") {
	case "hidden", "collapse":
		l.invisible = true
	case "visible", "initial":
		l.invisible = false
	}

	if n.Data == "font" && attr(n, "size") != "" {
		l.fontSize = 16
	}
	l.fontSize = fontSize(value("font-size"), l.fontSize)

	if bg := attr(n, "bgcolor"); bg != "" {
		l.background = parseColor(strings.ToLower(bg))
	}
	if bg := value("background-color"); bg != "" {
		l.background = background(bg, l.background)
	}
	if image := value("background-image"); image != "" && image != "none" || attr(n, "background") != "" {
		l.background = ""
	}

	switch c := value("color"); {
	case c == "inherit":
	case c != "":
		l.color = parseColor(c)
	case n.Data == "font" && attr(n, "color") != "":
		l.color = parseColor(strings.ToLower(attr(n, "color")))
	case n.Data == "a" && attr(n, "href") != "":
		l.color = "" // links have their own
	}
	return l, false
}

func isZero(v string) bool {
	m := size.FindStringSubmatch(v)
	return m != nil && strings.Trim(m[1], "0.") == ""
}

func fontSize(v string, parent float64) float64 {
	switch v {
	case "", "inherit", "unset", "smaller", "larger":
		return parent
	}
	m := size.FindStringSubmatch(v)
	if m == nil {
		return 16 // a named size, or one we can't work out
	}
	x, _ := strconv.ParseFloat(m[1], 64)
	switch m[2] {
	case "pt":
		return x * 4 / 3
	case "em":
		return x * parent
	case "rem":
		return x * 16
	case "%":
		return x * parent / 100
	}
	return x
}

// background reads the colour out of a background value; under shows through
// when it sets none.
func background(v, under string) string {
	known := true
	for _, token := range colorTokens.FindAllString(v, -1) {
		if c := parseColor(token); c != "" && c != "transparent" {
			return c
		} else if c == "" && !noColor.MatchString(token) {
			known = false
		}
	}
	if known {
		return under
	}
	return ""
}

// parseColor returns v as #rrggbb, "transparent", or "" for a colour it
// doesn't know.
func parseColor(v string) string {
	v = strings.TrimSpace(v)
	if c, ok := colorNames[v]; ok {
		return c
	}
	if hex, ok := strings.CutPrefix(v, "#"); ok {
		if len(hex) == 3 || len(hex) == 4 {
			var b strings.Builder
			for _, c := range hex {
				b.WriteRune(c)
				b.WriteRune(c)
			}
			hex = b.String()
		}
		if len(hex) == 8 {
			alpha := hex[6:]
			if alpha == "00" {
				return "transparent"
			}
			if alpha != "ff" {
				return ""
			}
			hex = hex[:6]
		}
		if _, err := strconv.ParseUint(hex, 16, 32); err != nil || len(hex) != 6 {
			return ""
		}
		return "#" + hex
	}
	if !strings.HasPrefix(v, "rgb") {
		return ""
	}
	parts := colorParts.FindAllString(v, -1)
	if len(parts) == 4 {
		alpha, _ := strconv.ParseFloat(strings.TrimSuffix(parts[3], "%"), 64)
		if alpha == 0 {
			return "transparent"
		}
		if parts[3] != "100%" && alpha != 1 {
			return ""
		}
		parts = parts[:3]
	}
	if len(parts) != 3 {
		return ""
	}
	out := []byte("#")
	for _, p := range parts {
		x, err := strconv.ParseUint(p, 10, 8)
		if err != nil {
			return ""
		}
		if x < 16 {
			out = append(out, '0')
		}
		out = strconv.AppendUint(out, x, 16)
	}
	return string(out)
}

func attr(n *html.Node, name string) string {
	for _, a := range n.Attr {
		if a.Key == name {
			return a.Val
		}
	}
	return ""
}
