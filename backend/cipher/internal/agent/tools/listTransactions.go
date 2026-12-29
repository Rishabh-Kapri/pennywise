package tools

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

type listInput struct {
	StartDate  string   `json:"start_date,omitempty" jsonschema:"first day, YYYY-MM-DD; leave out for no limit"`
	EndDate    string   `json:"end_date,omitempty" jsonschema:"last day, YYYY-MM-DD; leave out for no limit"`
	Accounts   []string `json:"accounts,omitempty" jsonschema:"names or ids"`
	Categories []string `json:"categories,omitempty" jsonschema:"names or ids of categories or category groups"`
	Payees     []string `json:"payees,omitempty" jsonschema:"names or ids"`
	Tags       []string `json:"tags,omitempty" jsonschema:"names or ids; any of them matches"`
	Direction  string   `json:"direction,omitempty" jsonschema:"only money in or only money out; both if left out"`
	MinAmount  *float64 `json:"min_amount,omitempty" jsonschema:"smallest amount, without a sign"`
	MaxAmount  *float64 `json:"max_amount,omitempty" jsonschema:"largest amount, without a sign"`
	ToReview   bool     `json:"to_review,omitempty" jsonschema:"only those waiting for the user's review"`
	Transfers  *bool    `json:"include_transfers,omitempty" jsonschema:"false leaves out moves between the user's own accounts, as when asked about purchases; true if left out"`
	Sort       string   `json:"sort,omitempty" jsonschema:"newest if left out; largest goes by amount and has no further pages"`
	Limit      int      `json:"limit,omitempty" jsonschema:"how many to return, 1 to 100; 25 if left out"`
	Cursor     string   `json:"cursor,omitempty" jsonschema:"next_cursor of the previous page, with the same filters"`
}

type transactionRow struct {
	ID       string     `json:"id"`
	Date     string     `json:"date"`
	Amount   float64    `json:"amount"`
	Payee    string     `json:"payee,omitempty"`
	Account  string     `json:"account"`
	Category string     `json:"category,omitempty"`
	Split    []splitRow `json:"split,omitempty"`
	Tags     []string   `json:"tags,omitempty"`
	Transfer bool       `json:"transfer,omitempty"`
	Status   string     `json:"status,omitempty"`
}

type splitRow struct {
	Category string  `json:"category"`
	Amount   float64 `json:"amount"`
}

var listTransactionsTool = define("list_transactions", "List transactions",
	"Single transactions, with the count and sums of every match. Money out is negative. The sums include transfers between accounts, so use summarize_money for spending or income.",
	map[string][]any{"direction": {"in", "out"}, "sort": {"newest", "oldest", "largest"}}, listTransactions)

func listTransactions(ctx context.Context, r *request, in listInput) (any, error) {
	if r.totalsOnly {
		return nil, wrong("The user lets this connection see totals only, so it can't list transactions. Use summarize_money, or tell them they can change this in Settings → Connected agents.")
	}
	filter := model.TransactionFilter{MinAmount: in.MinAmount, MaxAmount: in.MaxAmount, Limit: 25, CursorString: in.Cursor}
	for _, day := range []struct {
		field, value string
		to           **string
	}{{"start_date", in.StartDate, &filter.StartDate}, {"end_date", in.EndDate, &filter.EndDate}} {
		if day.value == "" {
			continue
		}
		if _, err := parseDay(day.field, day.value); err != nil {
			return nil, err
		}
		*day.to = &day.value
	}
	if in.StartDate != "" && in.EndDate != "" && in.StartDate > in.EndDate {
		return nil, wrong("start_date is after end_date.")
	}
	switch in.Direction {
	case "":
	case "in", "out":
		moneyIn := in.Direction == "in"
		filter.MoneyIn = &moneyIn
	default:
		return nil, wrong(`direction must be "in" or "out".`)
	}
	if in.Limit != 0 {
		if in.Limit < 1 || in.Limit > 100 {
			return nil, wrong("limit must be from 1 to 100.")
		}
		filter.Limit = uint64(in.Limit)
	}
	if in.Cursor != "" {
		if _, err := utils.DecodeCursor(in.Cursor); err != nil {
			return nil, wrong("The cursor isn't valid. Start again without it.")
		}
	}
	if in.ToReview {
		waiting := model.TransactionStatusUnapproved
		filter.Status = &waiting
	}
	filter.NoTransfers = in.Transfers != nil && !*in.Transfers
	switch in.Sort {
	case "", "newest":
	case "oldest":
		filter.SortOrder = "ASC"
	case "largest":
		if in.Cursor != "" {
			return nil, wrong("Sorted by largest there is only one page. Raise limit or narrow the filters.")
		}
		filter.LargestFirst = true
	default:
		return nil, wrong("sort must be newest, oldest or largest.")
	}
	var err error
	if filter.AccountIDs, err = r.names.ids(in.Accounts, model.NamedAccount); err != nil {
		return nil, err
	}
	if filter.CategoryIDs, err = r.names.categories(in.Categories); err != nil {
		return nil, err
	}
	if filter.PayeeIDs, err = r.names.ids(in.Payees, model.NamedPayee); err != nil {
		return nil, err
	}
	if filter.TagIDs, err = r.names.ids(in.Tags, model.NamedTag); err != nil {
		return nil, err
	}

	page, err := r.Transactions.GetAllNormalized(ctx, r.budgetID, &filter)
	if err != nil {
		return nil, err
	}
	out := struct {
		Count        int              `json:"count"`
		MoneyIn      float64          `json:"money_in"`
		MoneyOut     float64          `json:"money_out"`
		Transactions []transactionRow `json:"transactions"`
		NextCursor   string           `json:"next_cursor,omitempty"`
	}{Count: page.Total, Transactions: []transactionRow{}, NextCursor: page.Pagination.NextCursor}
	if page.Totals != nil {
		out.MoneyIn, out.MoneyOut = money(page.Totals.Inflow), money(page.Totals.Outflow)
	}
	for _, t := range page.Data {
		out.Transactions = append(out.Transactions, r.transaction(t))
	}
	return out, nil
}

// transaction is written out field by field: notes, bank text, places and
// account numbers must not slip in when the model grows.
func (r *request) transaction(t model.Transaction) transactionRow {
	row := transactionRow{
		ID: t.ID.String(), Date: string(t.Date), Amount: money(t.Amount),
		Payee: r.names.name(t.PayeeID), Account: r.names.name(t.AccountID), Category: r.names.name(t.CategoryID),
		Transfer: t.TransferAccountID != nil,
	}
	for _, part := range t.CategoryParts {
		row.Split = append(row.Split, splitRow{r.names.name(&part.CategoryID), money(part.Amount)})
	}
	if len(row.Split) > 0 {
		row.Category = ""
	}
	for _, tag := range t.TagIDs {
		row.Tags = append(row.Tags, r.names.name(&tag))
	}
	switch t.Status {
	case model.TransactionStatusUnapproved:
		row.Status = "to_review"
	case model.TransactionStatusRejected:
		row.Status = "rejected"
	}
	return row
}
