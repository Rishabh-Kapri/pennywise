package gmail

import (
	"testing"

	gmailv1 "google.golang.org/api/gmail/v1"
)

func headers(kv ...string) []*gmailv1.MessagePartHeader {
	var out []*gmailv1.MessagePartHeader
	for i := 0; i+1 < len(kv); i += 2 {
		out = append(out, &gmailv1.MessagePartHeader{Name: kv[i], Value: kv[i+1]})
	}
	return out
}

func TestSenderVerified(t *testing.T) {
	for name, tc := range map[string]struct {
		h    []*gmailv1.MessagePartHeader
		want bool
	}{
		"dmarc pass": {headers(
			"From", "Bank Alerts <alerts@bank.example>",
			"Authentication-Results", "mx.google.com; dkim=pass header.i=@mail.bank.example; spf=pass smtp.mailfrom=bounce@bank.example; dmarc=pass (p=REJECT) header.from=bank.example",
		), true},
		"dkim from a subdomain": {headers(
			"From", "alerts@bank.example",
			"Authentication-Results", "mx.google.com; dkim=pass header.i=@alerts.bank.example header.s=s1",
		), true},
		"forged from, sender's own domain signs": {headers(
			"From", "alerts@bank.example",
			"Authentication-Results", "mx.google.com; dkim=pass header.i=@attacker.example; spf=pass smtp.mailfrom=x@attacker.example; dmarc=fail header.from=bank.example",
		), false},
		"a results header the sender wrote": {headers(
			"From", "alerts@bank.example",
			"Authentication-Results", "evil.example; dmarc=pass header.from=bank.example",
		), false},
		"lookalike domain": {headers(
			"From", "alerts@bank.example",
			"Authentication-Results", "mx.google.com; dkim=pass header.i=@notbank.example",
		), false},
		"ambiguous sender": {headers("From", "alerts@bank.example", "From", "other@example.net", "Authentication-Results", "mx.google.com; dmarc=pass header.from=bank.example"), false},
		"no results":       {headers("From", "alerts@bank.example"), false},
	} {
		if got := senderVerified(tc.h); got != tc.want {
			t.Errorf("%s: got %v, want %v", name, got, tc.want)
		}
	}
}
