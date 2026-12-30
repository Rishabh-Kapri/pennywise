package tools

import (
	"context"
	"regexp"
	"slices"
	"strings"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils/narration"
	"github.com/google/uuid"
)

type transactionInput struct {
	ID string `json:"id" jsonschema:"the id from list_transactions"`
}

type transactionDetail struct {
	transactionRow
	Time         string       `json:"time,omitempty"`
	RecordedFrom []string     `json:"recorded_from,omitempty"`
	MoneyBack    []backRow    `json:"money_expected_back,omitempty"`
	Settles      []settlesRow `json:"pays_back,omitempty"`
}

type backRow struct {
	Kind     string  `json:"kind"`
	Amount   float64 `json:"amount"`
	Received float64 `json:"received"`
	Due      string  `json:"due_date,omitempty"`
	Status   string  `json:"status"`
}

type settlesRow struct {
	Kind string `json:"kind"`
	From string `json:"from"`
}

var sourceNames = map[string]string{"EMAIL": "bank email", "SMS": "bank text", "STATEMENT_LINE": "statement"}

var transactionTool = define("get_transaction", "One transaction",
	"One payment in full: its split, tags, the time the bank gave, what it was recorded from, and any refund or repayment expected for it. Without recorded_from it was added by hand, from a bill or by a repeating rule. Bank messages are never included.",
	nil, getTransaction)

func getTransaction(ctx context.Context, r *request, in transactionInput) (any, error) {
	if r.totalsOnly {
		return nil, wrong("The user lets this connection see totals only, so it can't open a transaction. They can change this in Settings → Connected agents.")
	}
	id, err := r.transactionID(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	page, err := r.Transactions.GetAllNormalized(ctx, r.budgetID, &model.TransactionFilter{IDs: []uuid.UUID{id}, Limit: 1})
	if err != nil {
		return nil, err
	}
	at := slices.IndexFunc(page.Data, func(t model.Transaction) bool { return t.ID == id })
	if at < 0 {
		return nil, wrong("There is no transaction with that id. It may have been deleted.")
	}
	t := page.Data[at]
	out := transactionDetail{transactionRow: r.transaction(t)}
	if t.OccurredAt != nil {
		out.Time = t.OccurredAt.In(narration.BankZone).Format("15:04")
	}
	sources, err := r.Sources.ListByTransaction(ctx, r.budgetID, id)
	if err != nil {
		return nil, err
	}
	for _, s := range sources {
		if name := sourceNames[s.Kind]; name != "" && !slices.Contains(out.RecordedFrom, name) {
			out.RecordedFrom = append(out.RecordedFrom, name)
		}
	}
	owed, err := r.API.Owed(ctx)
	if err != nil {
		return nil, err
	}
	for _, o := range owed {
		if o.Transaction != nil && o.Transaction.ID == id && o.Status != "closed" {
			row := backRow{Kind: o.Kind, Amount: money(o.Amount), Received: money(o.Received), Status: o.Status}
			if o.DueDate != nil {
				row.Due = *o.DueDate
			}
			out.MoneyBack = append(out.MoneyBack, row)
		}
		if slices.ContainsFunc(o.Matches, func(m model.ExpectedTransaction) bool { return m.ID == id }) {
			out.Settles = append(out.Settles, settlesRow{o.Kind, r.names.text("Someone", o.Party)})
		}
	}
	return out, nil
}

var idStartRe = regexp.MustCompile(`^[0-9a-f]{8}[0-9a-f-]{0,28}$`)

// transactionID reads a whole id, or the start of one as ref gives it.
func (r *request) transactionID(ctx context.Context, text string) (uuid.UUID, error) {
	text = strings.ToLower(strings.TrimSpace(text))
	if id, err := uuid.Parse(text); err == nil {
		return id, nil
	}
	if !idStartRe.MatchString(text) {
		return uuid.Nil, wrong("id must be a transaction's id, as list_transactions gives it.")
	}
	found, err := r.Data.TransactionsByID(ctx, r.budgetID, text)
	if err != nil {
		return uuid.Nil, err
	}
	switch len(found) {
	case 0:
		return uuid.Nil, wrong("There is no transaction with that id. It may have been deleted.")
	case 1:
		return found[0], nil
	}
	return uuid.Nil, wrong("Several transactions start with %s. Use one of: %s, %s.", text, found[0], found[1])
}
