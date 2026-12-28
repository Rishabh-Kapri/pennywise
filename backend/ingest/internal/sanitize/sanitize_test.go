package sanitize

import (
	"strings"
	"testing"
)

func TestText(t *testing.T) {
	got := Text(`<html><head><title>T</title><style>.x{}</style></head><body><!-- note -->
<p>Rs.500&nbsp;debited</p>
<table><tr><td>Amount</td><td>500</td></tr></table>
<div style="display: none">hidden inline</div><div hidden>hidden attribute</div>
<span style="font-size:0px">hidden zero</span><span style="font-size:0.9em">small</span>
<script>alert(1)</script>
<a href="https://evil.example/x">click</a> see https://visible.example/y now</body></html>`)

	for _, want := range []string{"Rs.500 debited", "Amount 500", "small", "click"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}
	for _, gone := range []string{"hidden", "alert", "note", "evil.example", "visible.example", ".x{}"} {
		if strings.Contains(got, gone) {
			t.Errorf("kept %q in %q", gone, got)
		}
	}
}

func TestTextKeepsPlainText(t *testing.T) {
	if got := Text("Rs 500 debited\nfrom a/c 1234"); got != "Rs 500 debited\nfrom a/c 1234" {
		t.Fatalf("got %q", got)
	}
}

func TestTextCapsLengthOnACharacter(t *testing.T) {
	if got := Text(strings.Repeat("₹", maxChars+10)); len([]rune(got)) != maxChars {
		t.Fatalf("got %d characters", len([]rune(got)))
	}
}

func TestHiddenEmailText(t *testing.T) {
	for _, attr := range []string{`style="opacity:0"`, `style="color:white;background-color:#fff"`, `style="font-size:1px"`, `style="font-size: 0.0px"`, `style="max-height:0; overflow:hidden"`, `class="normal preview"`, `aria-hidden="true"`, `style="color:rgb(255, 255, 255)"`} {
		raw := `<style>.preview {display:none!important}</style><div style="background:white">paid<span ` + attr + `>secret</span><span aria-hidden="false"> 500</span></div>`
		if got := Text(raw); got != "paid 500" {
			t.Errorf("%s: %q", attr, got)
		}
	}
}

func TestBankAlertFormatting(t *testing.T) {
	const alert = "Rs. 3599.00 has been debited from your HDFC Bank Credit Card"
	for _, template := range []string{
		`<style>
			@media screen and (min-device-width: 320px) and (max-device-width: 768px) {
				table { width: 100%; }
				.td { padding: 0px 25px; text-align: left; }
				.heading { text-align: center; padding: 0px 25px; }
				.cta { padding: 0px 25px; text-align: center; }
			}
		</style><table><tr><td class="td">PAYMENT</td></tr></table>`,
		`<style>@media only screen and (max-width:600px) {
			.wrapper {width:100% !important;} .payment {font-size:14px}
		}</style><table class="wrapper"><tr><td class="payment">PAYMENT</td></tr></table>`,
		`<style>@supports (display:grid) { @media screen {
			.card {display:grid; padding:var(--gap); width:calc(100% - 2em); custom-property:whatever}
		}}</style><div class="card" style="margin:var(--space)">PAYMENT</div>`,
		`<link rel="stylesheet" href="external.css"><div style="position:absolute">PAYMENT</div>`,
		`<style>@media screen {.a {width:100%} .secret {display:none}}</style><p class="secret">hidden</p><p>PAYMENT</p>`,
		`<img style="max-width:calc(100% - 1px)"><p>PAYMENT</p>`,
		`<div style="display:none;position:absolute">hidden</div><p>PAYMENT</p>`,
		`<div style="transform:scale(0)"> <br> </div><p>PAYMENT</p>`,
	} {
		if got := Text(strings.Replace(template, "PAYMENT", alert, 1)); got != alert {
			t.Errorf("template %s got %q", template, got)
		}
	}
}

func TestOnlyReallyHiddenTextIsRemoved(t *testing.T) {
	const page = `<div class="container"><p class="note big">PAID</p><p class="preheader note">SECRET</p></div>`
	for name, c := range map[string]struct{ css, body, want string }{
		"descendant rule hides only its target": {`.container .preheader{display:none}`, page, "PAID"},
		"compound rule needs every class":       {`.note.preheader{display:none}`, page, "PAID"},
		"tag, id and child selectors":           {`#x > p.a, td span{display:none}`, `<div id="x"><p class="a">SECRET</p><b><p class="a">PAID</p></b></div>`, "PAID"},
		"a rule for small screens":              {`@media only screen and (max-width:600px){.a{display:none!important}}`, `<p class="a">PAID</p>`, "PAID"},
		"a small-screen range":                  {`@media (width <= 480px), print{.a{display:none}}`, `<p class="a">PAID</p>`, "PAID"},
		"a rule for wide screens":               {`@media screen and (min-width:1px){.b{display:none}}`, `<p>PAID</p><p class="b">SECRET</p>`, "PAID"},
		"a nested rule and an HTML comment":     {`<!-- @media screen{@supports (display:grid){.b{display:none}}} -->`, `<p>PAID</p><p class="b">SECRET</p>`, "PAID"},
		"inline style beats a class":            {`.a{display:none}`, `<p class="a" style="display:block">PAID</p><p class="a">SECRET</p>`, "PAID"},
		"important beats inline style":          {`.a{display:none!important}`, `<p>PAID</p><p class="a" style="display:block">SECRET</p>`, "PAID"},
		"the more specific rule wins":           {`p.a{display:block}.a{display:none}`, `<p class="a">PAID</p><div class="a">SECRET</div>`, "PAID"},

		"white on a stylesheet background":     {`.h{background:#004c8f}`, `<div class="h"><span style="color:#ffffff">PAID</span></div>`, "PAID"},
		"white on a background image":          {`.h{background:url(x.png) #fff}`, `<div class="h"><span style="color:#fff">PAID</span></div>`, "PAID"},
		"white wrapper around dark text":       {``, `<div style="color:#fff"><b style="color:#111">PAID</b><font color="#333"></font>SECRET</div>`, "PAID"},
		"white wrapper around a coloured cell": {``, `<div style="color:#fff"><p style="background-color:#004c8f">PAID</p>SECRET</div>`, "PAID"},
		"white on white from the stylesheet":   {`.h{background:#FFF} .s{color:white}`, `<div class="h">PAID<span class="s">SECRET</span></div>`, "PAID"},
		"colour matching a class background":   {`.h{background-color:rgb(0, 76, 143)}`, `<div class="h">PAID<span style="color:#004c8f">SECRET</span></div>`, "PAID"},
		"transparent colour":                   {``, `<p>PAID</p><p style="color:rgba(0,0,0,0)">SECRET</p>`, "PAID"},

		"font size 0 wrapper with a sized child": {``, `<div style="font-size:0px">SECRET<div style="font-size:13px">PAID</div></div>`, "PAID"},
		"font shorthand resets the size":         {``, `<div style="font-size:0">SECRET<p style="font:bold 14px/20px Arial">PAID</p></div>`, "PAID"},
		"font size 0 children stay hidden":       {`.s{font-size:0}`, `<p>PAID</p><div class="s"><p style="font-size:2em">SECRET</p></div>`, "PAID"},
		"font shorthand hides":                   {``, `<p>PAID</p><p style="font:0/0 a">SECRET</p>`, "PAID"},
		"visible child of a hidden parent":       {``, `<div style="visibility:hidden">SECRET<p style="visibility:visible">PAID</p></div>`, "PAID"},
		"nothing shows inside display none":      {``, `<p>PAID</p><div style="display:none"><p style="display:block;font-size:13px">SECRET</p></div>`, "PAID"},
	} {
		if got := Text(`<style>` + c.css + `</style>` + c.body); got != c.want {
			t.Errorf("%s: got %q, want %q", name, got, c.want)
		}
	}
}

func TestStylesheetLimitsLeaveThePlainTextFallbackInControl(t *testing.T) {
	for _, css := range []string{
		strings.Repeat(" ", maxCSSBytes+1),
		strings.Repeat("@media all {", maxCSSDepth+2) + ".hidden{display:none}" + strings.Repeat("}", maxCSSDepth+2),
	} {
		if got := Text("<style>" + css + "</style>paid<span class='hidden'>hidden</span>"); got != "" {
			t.Fatalf("partial HTML after exceeding CSS limits: %q", got)
		}
	}
}
