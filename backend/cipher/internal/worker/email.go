package worker

import (
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/datetext"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// Keep grouped amounts together, including Indian digit grouping.
var emailNumber = regexp.MustCompile(`[0-9]+(,[0-9]+)*(\.[0-9]+)?`)

// messageMismatch says what was read that the message itself doesn't have. It
// runs without a model, so nothing is booked on a model's word alone.
func messageMismatch(m model.ReceivedMessage, e model.MessageEntities) string {
	switch m.Source {
	case model.MessageSourceEmail:
		if why := emailMismatch(plainBody(m), e); why != "" {
			return why
		}
	case model.MessageSourceSMS:
		if !statesAmount(m.Body, math.Abs(e.Amount)) {
			return "Couldn't find the extracted amount in the message. Check it before booking."
		}
	}
	if datetext.Contradicts(toPortMessage(m).Text(), e.Date) {
		return "Couldn't find the extracted date in the message. Check it before booking."
	}
	return ""
}

// This minimum evidence check runs even with the optional verifier disabled.
// The verifier can additionally distinguish a payment from a balance or refund.
func emailMismatch(body string, e model.MessageEntities) string {
	suffix := utils.CleanAccountString(e.Account)
	accountIndex, amountIndex := -1, -1
	for i, token := range emailNumber.FindAllString(body, -1) {
		if (accountIndex < 0 || accountIndex == amountIndex) && !strings.ContainsAny(token, ",.") && strings.HasSuffix(token, suffix) {
			accountIndex = i
		}
		amount, err := strconv.ParseFloat(strings.ReplaceAll(token, ",", ""), 64)
		if amountIndex < 0 && err == nil && amount == math.Abs(e.Amount) {
			amountIndex = i
		}
	}
	if amountIndex < 0 {
		return "Couldn't find the extracted amount in the email. Check it before booking."
	}
	// A single number cannot establish both the account and the amount.
	if suffix != "" && (accountIndex < 0 || accountIndex == amountIndex) {
		return "Couldn't find the extracted account digits in the email. Check the account before booking."
	}
	return ""
}

// statesAmount reports whether the text has the amount as one of its numbers.
func statesAmount(body string, want float64) bool {
	for _, token := range emailNumber.FindAllString(body, -1) {
		if amount, err := strconv.ParseFloat(strings.ReplaceAll(token, ",", ""), 64); err == nil && amount == want {
			return true
		}
	}
	return false
}
