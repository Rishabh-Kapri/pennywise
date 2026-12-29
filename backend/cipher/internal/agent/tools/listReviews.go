package tools

import (
	"cmp"
	"context"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

// maxReviewItems is how many of each kind are described.
const maxReviewItems = 10

type reviewsAnswer struct {
	Waiting int           `json:"waiting"`
	Groups  []reviewGroup `json:"groups"`
}

type reviewGroup struct {
	Kind  string       `json:"kind"`
	Count int          `json:"count"`
	Items []reviewItem `json:"items,omitempty"`
}

type reviewItem struct {
	// ID is a transaction's, for get_transaction.
	ID       string  `json:"transaction_id,omitempty"`
	Date     string  `json:"date,omitempty"`
	Name     string  `json:"name,omitempty"`
	Amount   float64 `json:"amount,omitempty"`
	Currency string  `json:"currency,omitempty"`
	Category string  `json:"category,omitempty"`
	Account  string  `json:"account,omitempty"`
	Why      string  `json:"why,omitempty"`
}

var reviewsTool = define("list_reviews", "Waiting for the user",
	"Everything in Pennywise that waits for the user to decide: payments_to_approve; bank_messages that couldn't be booked without them; bills_to_complete that couldn't be read; bills_to_match, where a payment may be the bill's; receipts_to_finish; refunds_to_expect that a shop announced; money_back_to_confirm; and loan_payments_to_split. Only up to 10 of each kind are described; count has them all. Money out is negative for payments and messages. The user settles them in the app. Messages and receipts are only those this user may see.",
	nil, listReviews)

func listReviews(ctx context.Context, r *request, _ struct{}) (any, error) {
	out := reviewsAnswer{Groups: []reviewGroup{}}
	add := func(kind string, count int, items []reviewItem) {
		if count == 0 {
			return
		}
		if r.totalsOnly {
			items = nil
		}
		out.Waiting += count
		out.Groups = append(out.Groups, reviewGroup{kind, count, items[:min(len(items), maxReviewItems)]})
	}

	waiting := model.TransactionStatusUnapproved
	page, err := r.Transactions.GetAllNormalized(ctx, r.budgetID, &model.TransactionFilter{Status: &waiting, Limit: maxReviewItems})
	if err != nil {
		return nil, err
	}
	var items []reviewItem
	for _, t := range page.Data {
		items = append(items, reviewItem{ID: t.ID.String(), Date: string(t.Date), Amount: money(t.Amount), Name: r.names.name(t.PayeeID),
			Category: r.names.name(t.CategoryID), Account: r.names.name(t.AccountID)})
	}
	add("payments_to_approve", page.Total, items)

	messages, err := r.API.WaitingMessages(ctx)
	if err != nil {
		return nil, err
	}
	items = nil
	for _, m := range messages.Items {
		item := reviewItem{Date: cmp.Or(m.Date, m.ReceivedOn), Name: r.names.text("Payee", m.Merchant), Amount: money(m.Amount), Why: string(m.Reason)}
		if m.Direction == "debit" {
			item.Amount = -item.Amount
		}
		if m.Currency != model.BudgetCurrency {
			item.Currency = m.Currency
		}
		items = append(items, item)
	}
	add("bank_messages", messages.Count, items)

	bills, err := r.API.Bills(ctx)
	if err != nil {
		return nil, err
	}
	var complete, match []reviewItem
	for _, b := range bills {
		if b.Status != "upcoming" && b.Status != "unconfirmed" {
			continue
		}
		item := reviewItem{Date: b.DueDate, Name: r.names.text("Bill", b.Party), Amount: money(b.Amount)}
		switch {
		case b.Problem != "": // its words may quote the bill
			complete = append(complete, item)
		case b.Suggestion != nil:
			item.ID = b.Suggestion.ID.String()
			match = append(match, item)
		}
	}
	add("bills_to_complete", len(complete), complete)
	add("bills_to_match", len(match), match)

	receipts, err := r.API.Receipts(ctx)
	if err != nil {
		return nil, err
	}
	items = nil
	for _, u := range receipts {
		if u.Status != model.ReceiptUploadWaiting {
			continue
		}
		// Nothing read off it: a model sees that only if the user allows receipts.
		items = append(items, reviewItem{Date: u.CreatedAt.Format(time.DateOnly), Account: r.names.name(&u.AccountID)})
	}
	add("receipts_to_finish", len(items), items)

	notices, err := r.API.RefundNotices(ctx)
	if err != nil {
		return nil, err
	}
	items = nil
	for _, n := range notices {
		items = append(items, reviewItem{Date: n.ReceivedOn, Name: r.names.text("Shop", n.Party), Amount: money(n.Amount)})
	}
	add("refunds_to_expect", len(items), items)

	owed, err := r.API.Owed(ctx)
	if err != nil {
		return nil, err
	}
	items = nil
	for _, o := range owed {
		if o.Follow == nil || o.Follow.State != "found" || o.Suggestion == nil {
			continue
		}
		items = append(items, reviewItem{ID: o.Suggestion.ID.String(), Date: o.Suggestion.Date, Name: r.names.text("Someone", o.Party), Amount: money(o.Suggestion.Amount)})
	}
	add("money_back_to_confirm", len(items), items)

	links, err := r.API.LoanLinks(ctx)
	if err != nil {
		return nil, err
	}
	items = nil
	for _, review := range links.Reviews {
		for _, p := range review.Payments {
			items = append(items, reviewItem{ID: p.ID.String(), Date: p.Date, Name: r.names.name(&review.SourceID), Amount: money(review.Total)})
		}
	}
	add("loan_payments_to_split", len(items), items)
	return out, nil
}
