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

func TestAmbiguousFormattingNeedsReview(t *testing.T) {
	for _, raw := range []string{`<style>#x {display:none}</style><p id="x">payment</p>`, `<span style="clip-path:inset(100%)">payment</span>`, `<div style="opacity:var(--hide)">payment</div>`, `<span style="transform:scale(0)">payment</span>`} {
		if _, review := Inspect(raw); !review {
			t.Errorf("accepted %s", raw)
		}
	}
	if got, review := Inspect(`<p style="color:#111;font-size:14px">paid</p><noscript>ignore</noscript>`); review || got != "paid" {
		t.Fatalf("%q %v", got, review)
	}
}
