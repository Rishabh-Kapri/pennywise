package service

import (
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

func TestFollowExpected(t *testing.T) {
	const today = "2026-03-20"
	due := func(d string) *string { return &d }
	credit := &model.ExpectedTransaction{ID: uuid.New(), Date: "2026-03-18", Payee: "Razorpay", Amount: 500}
	refund := model.ExpectedPayment{ID: uuid.New(), Kind: "refund", Party: "Amazon", Amount: 500, Status: "waiting", Since: "2026-03-10"}
	for _, test := range []struct {
		name     string
		change   func(*model.ExpectedPayment)
		syncDown bool
		state    string
		text     string
		alert    string
	}{
		{"waiting is silent", func(e *model.ExpectedPayment) { e.DueDate = due("2026-03-25") }, false,
			"watching", "Checking the money that comes in until 25 Mar.", ""},
		{"an outage is said while waiting", func(*model.ExpectedPayment) {}, true,
			"watching", "Checking the money that comes in. Email sync isn't working, so it may not show here.", ""},
		{"quiet for two weeks", func(e *model.ExpectedPayment) { e.Since = "2026-03-06" }, false,
			"check", "No sign of ₹500 after 14 days. Worth checking with Amazon.", "Still waiting on Amazon"},
		{"a loan without a date is never late", func(e *model.ExpectedPayment) { e.Kind, e.Since = "lent", "2026-01-01" }, false,
			"watching", "Checking the money that comes in.", ""},
		{"a new date restarts the wait", func(e *model.ExpectedPayment) { e.Since, e.DueDate = "2026-01-01", due("2026-03-27") }, false,
			"watching", "Checking the money that comes in until 27 Mar.", ""},
		{"late with email down doesn't blame the shop", func(e *model.ExpectedPayment) { e.Status, e.DueDate = "overdue", due("2026-03-15") }, true,
			"check", "₹500 was expected by 15 Mar. Email sync isn't working, so it may just be missing here.", "Still waiting on Amazon"},
		{"found", func(e *model.ExpectedPayment) { e.Suggestion, e.Why = credit, "both" }, false,
			"found", "₹500 from Razorpay came in on 18 Mar. Is this it?", "Refund from Amazon may be here"},
		{"another amount", func(e *model.ExpectedPayment) { e.Suggestion, e.Why, e.Amount = credit, "payer", 800 }, false,
			"found", "₹500 from Razorpay came in on 18 Mar, not the ₹800 you expect. Is it part of this?", "Refund from Amazon may be here"},
		{"a stranger's amount alone is silent", func(e *model.ExpectedPayment) { e.Suggestion, e.Why = credit, "amount" }, false,
			"watching", "Checking the money that comes in.", ""},
		{"and a lead once it's late", func(e *model.ExpectedPayment) {
			e.Suggestion, e.Why, e.Status, e.DueDate = credit, "amount", "overdue", due("2026-03-15")
		}, false, "check", "₹500 was expected by 15 Mar. ₹500 from Razorpay came in on 18 Mar. It could be this under another name.", "Still waiting on Amazon"},
	} {
		t.Run(test.name, func(t *testing.T) {
			e := refund
			test.change(&e)
			assert.Equal(t, &model.ExpectedFollow{State: test.state, Text: test.text}, followExpected(e, today, test.syncDown))
			_, title, _, _ := expectedAlert(e, today, test.syncDown)
			assert.Equal(t, test.alert, title)
			got := withFollow([]model.ExpectedPayment{e}, today, test.syncDown)[0]
			assert.Equal(t, test.state != "watching" && e.Suggestion != nil, got.Suggestion != nil)
		})
	}
	for _, status := range []string{"received", "closed"} {
		e := refund
		e.Status, e.Since = status, "2026-01-01"
		assert.Nil(t, followExpected(e, today, false), "it stops once "+status)
	}
}
