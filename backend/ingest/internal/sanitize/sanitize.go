// Package sanitize turns an email's HTML into the plain text the pipeline
// reads, leaving out what a reader wouldn't see. Hidden text and link targets are
// where a sender can address the model instead of the user.
package sanitize

import (
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

const maxChars = 8000

var (
	urls        = regexp.MustCompile(`https?://\S+`)
	spaces      = regexp.MustCompile(`[ \t\r\f\v\x{00A0}]+`)
	lineBreaks  = regexp.MustCompile(` ?\n[ \n]*`)
	cssComments = regexp.MustCompile(`(?s)/\*.*?\*/`)
	size        = regexp.MustCompile(`^([0-9]*\.?[0-9]+)(px|pt|em|rem|%)?$`)
	simpleClass = regexp.MustCompile(`^\.[a-zA-Z0-9_-]+$`)
	className   = regexp.MustCompile(`\.([a-zA-Z0-9_-]+)`)
)

var skipTags = map[string]bool{"script": true, "style": true, "head": true, "template": true, "noscript": true, "iframe": true, "object": true, "svg": true, "canvas": true, "textarea": true, "select": true}

var newlineTags = map[string]bool{
	"p": true, "div": true, "tr": true, "br": true, "li": true, "table": true,
	"h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true,
}

// Text returns the visible text of raw. It returns "" if raw can't be parsed.
func Text(raw string) string {
	text, _ := Inspect(raw)
	return text
}

// Inspect also flags styling that requires a renderer. Preserve the text
// for a person, but never feed an ambiguous rendering to a classifier.
func Inspect(raw string) (string, bool) {
	doc, err := html.Parse(strings.NewReader(raw))
	if err != nil {
		return "", true
	}
	uncertain := false
	var b strings.Builder
	// Class selectors in a hiding rule may depend on layout or ancestors.
	// Conservatively omit every class referenced by such a rule.
	hiddenClasses := map[string]bool{}
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		for _, a := range n.Attr {
			if n.Data == "link" && a.Key == "rel" && strings.Contains(strings.ToLower(a.Val), "stylesheet") {
				uncertain = true
			}
		}
		if n.Data != "style" {
			continue
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			css := cssComments.ReplaceAllString(child.Data, "")
			// Inspect each declaration block independently of its enclosing
			// @media or @supports rules. Grouping alone says nothing about visibility.
			depth := 0
			for rule := range strings.SplitSeq(css, "}") {
				depth += strings.Count(rule, "{")
				conditional := depth > 1
				depth--
				if strings.Contains(strings.ToLower(rule), "@import") {
					uncertain = true
				}
				start := strings.LastIndexByte(rule, '{')
				if start < 0 {
					continue
				}
				selector, body := rule[:start], rule[start+1:]
				selector = selector[strings.LastIndexByte(selector, '{')+1:]
				if uncertainStyle(body) {
					uncertain = true
				}
				if conditional && hidesText(body, "#ffffff") {
					uncertain = true
				}
				if hidesText(body, "") {
					if !simpleClass.MatchString(strings.TrimSpace(selector)) {
						uncertain = true
					}
					for _, match := range className.FindAllStringSubmatch(selector, -1) {
						hiddenClasses[match[1]] = true
					}
				}
			}
		}
	}
	walk(doc, &b, hiddenClasses, "#ffffff", false, &uncertain)

	text := urls.ReplaceAllString(b.String(), "")
	text = spaces.ReplaceAllString(text, " ")
	text = lineBreaks.ReplaceAllString(text, "\n")
	text = strings.TrimSpace(text)

	if chars := []rune(text); len(chars) > maxChars {
		text = string(chars[:maxChars])
	}
	return text, uncertain
}

// walk writes n's text to b, skipping hidden elements. Comments are never
// written, because only text nodes are.
func walk(n *html.Node, b *strings.Builder, hiddenClasses map[string]bool, background string, ambiguous bool, uncertain *bool) {
	if n.Type == html.TextNode {
		// Only inline styling on retained text can make its extraction ambiguous.
		if ambiguous && strings.TrimSpace(n.Data) != "" {
			*uncertain = true
		}
		b.WriteString(n.Data)
		return
	}
	if n.Type == html.ElementNode {
		if skipTags[n.Data] {
			return
		}
		var style string
		for _, a := range n.Attr {
			switch a.Key {
			case "hidden":
				return
			case "aria-hidden":
				if !strings.EqualFold(strings.TrimSpace(a.Val), "false") {
					return
				}
			case "class":
				for _, name := range strings.Fields(a.Val) {
					if hiddenClasses[name] {
						return
					}
				}
			case "style":
				style = a.Val
			case "bgcolor":
				background = color(a.Val)
			}
		}
		if style != "" {
			if hidesText(style, background) {
				return
			}
			ambiguous = ambiguous || uncertainStyle(style)
			if bg := backgroundColor(style); bg != "" {
				background = bg
			}
		}
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		walk(c, b, hiddenClasses, background, ambiguous, uncertain)
	}
	if n.Type == html.ElementNode {
		switch {
		case newlineTags[n.Data]:
			b.WriteByte('\n')
		case n.Data == "td" || n.Data == "th":
			b.WriteByte(' ') // keeps "Amount" and "500" apart
		}
	}
}

func color(v string) string {
	v = strings.ToLower(strings.Join(strings.Fields(v), ""))
	switch v {
	case "white", "#fff", "rgb(255,255,255)":
		return "#ffffff"
	case "black", "#000", "rgb(0,0,0)":
		return "#000000"
	}
	return v
}

func backgroundColor(style string) string {
	for prop, value := range declarations(style) {
		if prop == "background" || prop == "background-color" {
			return color(value)
		}
	}
	return ""
}

func declarations(style string) func(func(string, string) bool) {
	return func(yield func(string, string) bool) {
		for decl := range strings.SplitSeq(strings.ToLower(cssComments.ReplaceAllString(style, "")), ";") {
			key, value, ok := strings.Cut(decl, ":")
			value, _, _ = strings.Cut(value, "!")
			if ok && !yield(strings.TrimSpace(key), strings.TrimSpace(value)) {
				return
			}
		}
	}
}

// Only simple visibility values are interpreted locally. Layout, dynamic
// styles and CSS escapes cannot be resolved by the HTML tokenizer.
func uncertainStyle(style string) bool {
	if strings.ContainsAny(style, "\\{}") {
		return true
	}
	for key, v := range declarations(style) {
		if (key == "display" || key == "visibility" || key == "color") && strings.Contains(v, "var(") {
			return true
		}
		switch key {
		case "opacity", "font-size", "max-height", "max-width":
			if !size.MatchString(v) && v != "none" && v != "inherit" {
				return true
			}
		case "position":
			if v == "absolute" || v == "fixed" {
				return true
			}
		case "clip", "clip-path", "filter", "transform", "mask", "mask-image", "animation", "content-visibility", "text-indent", "-webkit-text-fill-color":
			return true
		case "color", "background", "background-color":
			if strings.Contains(v, "rgba(") || strings.Contains(v, "hsla(") || strings.HasPrefix(v, "#") && (len(v) == 5 || len(v) == 9) {
				return true
			}
		}
	}
	return false
}

func hidesText(style, background string) bool {
	if bg := backgroundColor(style); bg != "" {
		background = bg
	}
	for key, v := range declarations(style) {
		switch key {
		case "display":
			if v == "none" {
				return true
			}
		case "visibility":
			if v == "hidden" || v == "collapse" {
				return true
			}
		case "color":
			if v == "transparent" || color(v) == background {
				return true
			}
		case "opacity", "font-size", "max-height", "max-width":
			m := size.FindStringSubmatch(v)
			if m == nil {
				continue
			}
			x, _ := strconv.ParseFloat(m[1], 64)
			if x == 0 || key == "opacity" && (x < 0.05 || m[2] == "%" && x < 5) {
				return true
			}
			if key == "font-size" {
				switch m[2] {
				case "px", "pt":
					if x <= 1 {
						return true
					}
				case "em", "rem":
					if x <= 0.1 {
						return true
					}
				case "%":
					if x <= 10 {
						return true
					}
				}
			}
		}
	}
	return false
}
