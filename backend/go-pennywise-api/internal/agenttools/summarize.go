package agenttools

import (
	"context"
	"math"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
)

type summarizeInput struct {
	Show       string   `json:"show,omitempty" jsonschema:"spending if left out"`
	GroupBy    string   `json:"group_by,omitempty" jsonschema:"what to have a row for; leave out for the total only"`
	StartDate  string   `json:"start_date,omitempty" jsonschema:"first day, YYYY-MM-DD; this month's if both dates are left out"`
	EndDate    string   `json:"end_date,omitempty" jsonschema:"last day, YYYY-MM-DD; today if left out"`
	Compare    bool     `json:"compare,omitempty" jsonschema:"also give the period before: the same days one month back for this month, the twelve months before for a year"`
	Accounts   []string `json:"accounts,omitempty" jsonschema:"names or ids"`
	Categories []string `json:"categories,omitempty" jsonschema:"names or ids of categories or category groups"`
	Payees     []string `json:"payees,omitempty" jsonschema:"names or ids"`
	Tags       []string `json:"tags,omitempty" jsonschema:"names or ids; any of them matches"`
	Limit      int      `json:"limit,omitempty" jsonschema:"most rows to return, 1 to 100; 20 if left out. The rest are added up in other"`
}

type summary struct {
	Show     model.MoneyFlow `json:"show"`
	Period   period          `json:"period"`
	Total    float64         `json:"total"`
	Count    *int            `json:"transactions,omitempty"`
	Average  *float64        `json:"average_per_month,omitempty"`
	Previous *previousTotal  `json:"previous,omitempty"`
	Rows     []summaryRow    `json:"rows,omitempty"`
	Other    *summaryRow     `json:"other,omitempty"`
	Note     string          `json:"note,omitempty"`
}

type previousTotal struct {
	period
	Total         float64  `json:"total"`
	Change        float64  `json:"change"`
	ChangePercent *float64 `json:"change_percent,omitempty"`
}

type summaryRow struct {
	Name     string   `json:"name"`
	Amount   float64  `json:"amount"`
	Percent  *float64 `json:"percent_of_total,omitempty"`
	Count    *int     `json:"transactions,omitempty"`
	Previous *float64 `json:"previous,omitempty"`
}

var summarizeTool = define("summarize_money", "Add up money",
	"Total spending or income for a period, split by category, category group, payee, account, tag or month, and compared with the period before if asked. Spending is what was paid minus refunds. Transfers between the user's own accounts and opening balances aren't counted.",
	map[string][]any{
		"show": {model.MoneySpending, model.MoneyIncome},
		"group_by": {model.GroupByCategory, model.GroupByCategoryGroup, model.GroupByPayee, model.GroupByAccount,
			model.GroupByTag, model.GroupByMonth},
	}, summarize)

func summarize(ctx context.Context, r *request, in summarizeInput) (any, error) {
	q := model.MoneySummaryQuery{Flow: model.MoneyFlow(in.Show), GroupBy: model.MoneyGrouping(in.GroupBy)}
	switch q.Flow {
	case "":
		q.Flow = model.MoneySpending
	case model.MoneySpending, model.MoneyIncome:
	default:
		return nil, wrong(`show must be "spending" or "income".`)
	}
	switch q.GroupBy {
	case "", model.GroupByCategory, model.GroupByCategoryGroup, model.GroupByPayee, model.GroupByAccount, model.GroupByTag, model.GroupByMonth:
	default:
		return nil, wrong("group_by must be category, category_group, payee, account, tag or month.")
	}
	if q.Flow == model.MoneyIncome && (len(in.Categories) > 0 || q.GroupBy == model.GroupByCategory || q.GroupBy == model.GroupByCategoryGroup) {
		return nil, wrong("Income has no categories. Group it by payee, account, tag or month.")
	}
	limit := in.Limit
	if limit == 0 {
		limit = 20
	}
	if limit < 1 || limit > 100 {
		return nil, wrong("limit must be from 1 to 100.")
	}
	p, err := r.period(in.StartDate, in.EndDate)
	if err != nil {
		return nil, err
	}
	if r.totalsOnly {
		if err := r.checkTotals(p, q.GroupBy, in); err != nil {
			return nil, err
		}
	}
	if q.AccountIDs, err = r.names.ids(in.Accounts, model.NamedAccount); err != nil {
		return nil, err
	}
	if q.CategoryIDs, err = r.names.categories(in.Categories); err != nil {
		return nil, err
	}
	if q.PayeeIDs, err = r.names.ids(in.Payees, model.NamedPayee); err != nil {
		return nil, err
	}
	if q.TagIDs, err = r.names.ids(in.Tags, model.NamedTag); err != nil {
		return nil, err
	}

	total, count, rows, err := r.sum(ctx, q, p)
	if err != nil {
		return nil, err
	}
	out := summary{Show: q.Flow, Period: p, Total: total, Count: r.count(count)}
	if months := p.wholeMonths(); months > 1 {
		average := money(total / float64(months))
		out.Average = &average
	}
	var before map[uuid.UUID]float64
	if in.Compare {
		prev := p.previous()
		beforeTotal, _, beforeRows, err := r.sum(ctx, q, prev)
		if err != nil {
			return nil, err
		}
		out.Previous = &previousTotal{period: prev, Total: beforeTotal, Change: money(total - beforeTotal), ChangePercent: percent(total-beforeTotal, beforeTotal)}
		// A month's row has no counterpart; the months before aren't the same ones.
		if q.GroupBy != "" && q.GroupBy != model.GroupByMonth {
			before = map[uuid.UUID]float64{}
			seen := map[uuid.UUID]bool{}
			for _, row := range rows {
				seen[idOf(row)] = true
			}
			for _, row := range beforeRows {
				before[idOf(row)] = row.Amount
				if !seen[idOf(row)] { // spent on before, but not now
					rows = append(rows, model.MoneySummaryRow{ID: row.ID})
				}
			}
		}
	}

	if q.GroupBy == model.GroupByMonth {
		out.Rows = r.monthRows(p, rows, total)
		return out, nil
	}
	for i, row := range rows {
		previous := before[idOf(row)]
		if i >= limit {
			if out.Other == nil {
				out.Other = &summaryRow{Name: "Other", Count: r.count(0)}
				if before != nil {
					out.Other.Previous = new(float64)
				}
			}
			out.Other.Amount = money(out.Other.Amount + row.Amount)
			if out.Other.Count != nil {
				*out.Other.Count += row.Count
			}
			if before != nil {
				*out.Other.Previous = money(*out.Other.Previous + previous)
			}
			continue
		}
		item := summaryRow{Name: r.rowName(q, row), Amount: money(row.Amount), Percent: percent(row.Amount, total), Count: r.count(row.Count)}
		if before != nil {
			item.Previous = &previous
		}
		out.Rows = append(out.Rows, item)
	}
	if out.Other != nil {
		out.Other.Percent = percent(out.Other.Amount, total)
	}
	if q.GroupBy == model.GroupByTag {
		out.Note = "A transaction with several tags is in each one's row, so the rows can add up to more than the total."
	}
	return out, nil
}

// checkTotals keeps a connection that sees totals only from cutting the money
// so fine that a total is a single payment.
func (r *request) checkTotals(p period, by model.MoneyGrouping, in summarizeInput) error {
	const change = "The user lets this connection see totals only. They can change this in Settings → Connected agents."
	switch by {
	case model.GroupByPayee, model.GroupByAccount, model.GroupByTag:
		return wrong("Totals can't be split by %s. %s", by, change)
	}
	if len(in.Payees)+len(in.Tags)+len(in.Accounts) > 0 {
		return wrong("Totals can't be filtered by payee, tag or account. %s", change)
	}
	start, end := p.times()
	if start.Day() != 1 || !end.Equal(lastOfMonth(end)) && !end.Equal(r.today) {
		return wrong("The period must be whole months, or end today. %s", change)
	}
	return nil
}

// sum runs the query for a period and gives its total. The total has a query of
// its own when rows overlap or a transaction can be in two of them.
func (r *request) sum(ctx context.Context, q model.MoneySummaryQuery, p period) (total float64, count int, rows []model.MoneySummaryRow, err error) {
	q.StartDate, q.EndDate = p.Start, p.End
	if q.GroupBy != "" {
		if rows, err = r.Data.Summarize(ctx, r.budgetID, q); err != nil {
			return 0, 0, nil, err
		}
		q.GroupBy = ""
	}
	all, err := r.Data.Summarize(ctx, r.budgetID, q)
	if err != nil {
		return 0, 0, nil, err
	}
	for _, row := range all {
		total, count = money(row.Amount), row.Count
	}
	return total, count, rows, nil
}

func (r *request) monthRows(p period, rows []model.MoneySummaryRow, total float64) []summaryRow {
	byMonth := map[string]model.MoneySummaryRow{}
	for _, row := range rows {
		byMonth[row.Month] = row
	}
	var out []summaryRow
	for _, month := range p.months() {
		row := byMonth[month]
		out = append(out, summaryRow{Name: month, Amount: money(row.Amount), Percent: percent(row.Amount, total), Count: r.count(row.Count)})
	}
	return out
}

func (r *request) rowName(q model.MoneySummaryQuery, row model.MoneySummaryRow) string {
	if row.ID != nil {
		return r.names.name(row.ID)
	}
	switch q.GroupBy {
	case model.GroupByPayee:
		return "No payee"
	case model.GroupByTag:
		return "No tag"
	}
	return "Uncategorized"
}

// count is left out for a connection that sees totals only: a count of one
// says the total is a single payment.
func (r *request) count(n int) *int {
	if r.totalsOnly {
		return nil
	}
	return &n
}

func idOf(row model.MoneySummaryRow) uuid.UUID {
	if row.ID == nil {
		return uuid.Nil
	}
	return *row.ID
}

// percent is nil when it would mean nothing.
func percent(part, whole float64) *float64 {
	if whole <= 0 {
		return nil
	}
	p := math.Round(part/whole*1000) / 10
	if p == 0 {
		p = 0
	}
	return &p
}
