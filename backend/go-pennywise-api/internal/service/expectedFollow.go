package service

import (
	"fmt"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

// quietDays is how long a refund without a due date may show no sign of
// arriving. Most take 5 to 10 days.
const quietDays = 14

// followExpected says where an expected payment stands today, or nil once it's
// settled or closed. syncDown means bank emails may be missing.
func followExpected(e model.ExpectedPayment, today string, syncDown bool) *model.ExpectedFollow {
	if e.Status != "waiting" && e.Status != "overdue" {
		return nil
	}
	left, credit := rupees(e.Amount-e.Received), ""
	if s := e.Suggestion; s != nil {
		payer := s.Payee
		if payer == "" {
			payer = "an unknown payer"
		}
		credit = fmt.Sprintf("%s from %s came in on %s", rupees(s.Amount), payer, shortDate(s.Date))
	}
	switch e.Why {
	case "both":
		return &model.ExpectedFollow{State: "found", Text: credit + ". Is this it?"}
	case "payer":
		return &model.ExpectedFollow{State: "found", Text: fmt.Sprintf("%s, not the %s you expect. Is it part of this?", credit, left)}
	}
	waited := daysBetween(e.Since, today)
	late := ""
	switch {
	case e.Status == "overdue" && e.DueDate != nil:
		late = fmt.Sprintf("%s was expected by %s.", left, shortDate(*e.DueDate))
	case e.Kind == "refund" && e.DueDate == nil && waited >= quietDays:
		late = fmt.Sprintf("No sign of %s after %d days.", left, waited)
	default:
		text := "Checking the money that comes in"
		if e.DueDate != nil {
			text += " until " + shortDate(*e.DueDate)
		}
		if syncDown {
			return &model.ExpectedFollow{State: "watching", Text: text + ". Email sync isn't working, so it may not show here."}
		}
		return &model.ExpectedFollow{State: "watching", Text: text + "."}
	}
	switch {
	case e.Why == "amount":
		late += " " + credit + ". It could be this under another name."
	case syncDown:
		late += " Email sync isn't working, so it may just be missing here."
	case e.Kind != "lent":
		late += " Worth checking with " + e.Party + "."
	}
	return &model.ExpectedFollow{State: "check", Text: late}
}

// withFollow adds where each stands. A credit that only shares the amount
// stays out of sight until the payment is late.
func withFollow(list []model.ExpectedPayment, today string, syncDown bool) []model.ExpectedPayment {
	for i := range list {
		e := &list[i]
		e.Follow = followExpected(*e, today, syncDown)
		if e.Why == "amount" && (e.Follow == nil || e.Follow.State != "check") {
			e.Suggestion, e.Why = nil, ""
		}
	}
	return list
}

// expectedAlert is the reminder an expected payment needs now, if any. Each
// credit, due date and silence is one subject, so each is raised once.
func expectedAlert(e model.ExpectedPayment, today string, syncDown bool) (key, title, body string, ok bool) {
	follow := followExpected(e, today, syncDown)
	if follow == nil || follow.State == "watching" {
		return "", "", "", false
	}
	key = "owed:" + e.ID.String()
	switch {
	case follow.State == "found":
		title = e.Party + " may have paid you back"
		if e.Kind == "refund" {
			title = "Refund from " + e.Party + " may be here"
		}
		key += ":found:" + e.Suggestion.ID.String()
	case e.DueDate != nil:
		key, title = key+":"+*e.DueDate, "Still waiting on "+e.Party
	default:
		key, title = key+":quiet", "Still waiting on "+e.Party
	}
	return key, title, follow.Text, true
}
