package gmail

import (
	"net/mail"
	"strings"

	gmailv1 "google.golang.org/api/gmail/v1"
)

// gmailAuthServer names the Authentication-Results header Gmail adds when it
// receives a message. Headers with another name were written by someone
// else, possibly the sender, and say nothing.
const gmailAuthServer = "mx.google.com"

// senderVerified reports whether Gmail authenticated the From address's
// domain: DMARC passed, or DKIM or SPF passed for that domain or one under
// it. A forged "From: alerts@bank" fails all three.
func senderVerified(headers []*gmailv1.MessagePartHeader) bool {
	fromCount := 0
	for _, h := range headers {
		if h != nil && strings.EqualFold(h.Name, "From") {
			fromCount++
		}
	}
	if fromCount != 1 {
		return false
	}
	from := fromDomain(headerValue(headers, "From"))
	if from == "" {
		return false
	}
	results := gmailAuthResults(headers)
	if results == "" {
		return false
	}
	for _, clause := range strings.Split(results, ";") {
		fields := strings.Fields(strings.ToLower(clause))
		if len(fields) == 0 {
			continue
		}
		method, result, _ := strings.Cut(fields[0], "=")
		if result != "pass" {
			continue
		}
		for _, f := range fields[1:] {
			key, value, ok := strings.Cut(f, "=")
			if !ok {
				continue
			}
			domain := value
			if at := strings.LastIndexByte(domain, '@'); at >= 0 {
				domain = domain[at+1:]
			}
			switch {
			case method == "dmarc" && key == "header.from" && aligned(domain, from):
				return true
			case method == "dkim" && (key == "header.i" || key == "header.d") && aligned(domain, from):
				return true
			case method == "spf" && key == "smtp.mailfrom" && aligned(domain, from):
				return true
			}
		}
	}
	return false
}

// gmailAuthResults is the first Authentication-Results header Gmail wrote.
// Gmail adds its own above the ones already in the message.
func gmailAuthResults(headers []*gmailv1.MessagePartHeader) string {
	for _, h := range headers {
		if h == nil || !strings.EqualFold(h.Name, "Authentication-Results") {
			continue
		}
		server, _, _ := strings.Cut(strings.TrimSpace(h.Value), ";")
		if strings.EqualFold(strings.TrimSpace(server), gmailAuthServer) {
			return h.Value
		}
	}
	return ""
}

// fromDomain is the lowercased domain of a From header, blank if unreadable.
func fromDomain(from string) string {
	addr, err := mail.ParseAddress(from)
	if err != nil {
		return ""
	}
	_, domain, ok := strings.Cut(addr.Address, "@")
	if !ok {
		return ""
	}
	return strings.ToLower(strings.TrimSuffix(domain, "."))
}

// aligned reports whether the authenticated domain is the From domain, or
// one of the two is under the other (alerts.bank.com and bank.com).
func aligned(authenticated, from string) bool {
	authenticated = strings.TrimSuffix(strings.TrimSpace(authenticated), ".")
	if authenticated == "" || from == "" {
		return false
	}
	return authenticated == from || strings.HasSuffix(authenticated, "."+from) || strings.HasSuffix(from, "."+authenticated)
}
