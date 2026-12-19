package utils

import "testing"

func TestCleanAccountStringTakesTheLastDigits(t *testing.T) {
	cases := map[string]string{
		"Card 4111 XXXX XXXX 1234": "1234",
		"A/c XX5678":               "5678",
		"HDFC 4567":                "4567",
		"no digits":                "",
		"":                         "",
	}
	for in, want := range cases {
		if got := CleanAccountString(in); got != want {
			t.Errorf("CleanAccountString(%q) = %q, want %q", in, got, want)
		}
	}
}
