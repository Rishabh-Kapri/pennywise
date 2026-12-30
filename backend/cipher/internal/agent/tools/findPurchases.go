package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/memory"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/privacy"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

const (
	findPurchasesToolName     = privacy.PurchasesTool
	findPurchasesDefaultLimit = 8
	findPurchasesMaxLimit     = 30
)

// Purchases is where the user's remembered purchases come from.
type Purchases interface {
	Episodes(ctx context.Context, q sharedModel.MemoryEpisodeSearch) ([]sharedModel.MemoryEpisode, error)
}

// PurchaseRecords says how the payments behind purchases are filed now.
type PurchaseRecords interface {
	Purchases(ctx context.Context, budgetID, userID uuid.UUID, transactionIDs []uuid.UUID) ([]sharedModel.PurchaseRecord, error)
}

// FindPurchasesTool searches what the user bought, by meaning and by date.
// Code does everything with dates: small models name a period well, but get its
// days and "how long ago" wrong.
type FindPurchasesTool struct {
	purchases Purchases
	records   PurchaseRecords
	location  *time.Location
	now       func() time.Time
}

func NewFindPurchasesTool(purchases Purchases, records PurchaseRecords, location *time.Location) Tool {
	if location == nil {
		location = time.Local
	}
	return FindPurchasesTool{purchases: purchases, records: records, location: location, now: time.Now}
}

type findPurchasesArgs struct {
	Item   string `json:"item"`
	Period string `json:"period"`
	From   string `json:"from"`
	To     string `json:"to"`
	Order  string `json:"order"`
	Limit  int    `json:"limit"`
}

type purchaseRow struct {
	Date    string `json:"date"` // 3 November 2026
	DaysAgo int    `json:"daysAgo"`
	// DateFrom is payment when the receipt had no date to go by.
	DateFrom string `json:"dateFrom"`
	Payee    string `json:"payee,omitempty"`
	// Category is where the user filed the payment, several when it is split.
	Category string `json:"category,omitempty"`
	// Items are the things on the receipt, each on its own so that a model can
	// pick from them. Bought is the remembered line, when the receipt is gone.
	Items  []string `json:"items,omitempty"`
	Bought string   `json:"bought,omitempty"`
	// ByCategory takes the place of Items when the payment is split.
	ByCategory    map[string][]string `json:"itemsByCategory,omitempty"`
	TransactionID string              `json:"transactionId,omitempty"`
}

type findPurchasesResult struct {
	From      string        `json:"from,omitempty"`
	To        string        `json:"to,omitempty"`
	Purchases []purchaseRow `json:"purchases"`
	Note      string        `json:"note,omitempty"`
}

func (t FindPurchasesTool) Definition() sharedModel.ToolDefiniton {
	periods := make([]any, len(memory.PeriodNames))
	for i, name := range memory.PeriodNames {
		periods[i] = name
	}
	return sharedModel.ToolDefiniton{
		Name: findPurchasesToolName,
		Description: "Find things the user bought, from their receipts: what was bought and on which day. " +
			"It searches by words and by meaning, so results can be about other things: use only the ones that match. " +
			"category is where the user filed the payment, and tells what kind of purchase it was. Things from a café or restaurant are a meal out, not shopping. The name printed on the receipt is in brackets. Ask once for each thing or time the user wants to know about. No amounts: get_transaction has them, by transactionId.",
		InputSchema: sharedModel.ToolSchema{
			Type: "object",
			Properties: map[string]sharedModel.ToolSchema{
				"item":   {Type: "string", Description: "What to look for, as the user said it, such as \"treadmill\" or a brand. Leave out for everything in the period."},
				"period": {Type: "string", Enum: &periods, Description: "A named period, worked out for you. Prefer it to from and to. Weeks start on Monday."},
				"from":   {Type: "string", Description: "First day, YYYY-MM-DD, for any other period."},
				"to":     {Type: "string", Description: "Last day, YYYY-MM-DD, for any other period."},
				"order":  {Type: "string", Enum: &[]any{"best_match", "newest", "oldest"}, Description: "newest for \"when did I last buy\", oldest for \"when did I first buy\". Defaults to best_match."},
				"limit":  {Type: "integer", Description: fmt.Sprintf("How many to return. Default %d, maximum %d.", findPurchasesDefaultLimit, findPurchasesMaxLimit)},
			},
			Required:             []string{},
			AdditionalProperties: false,
		},
	}
}

func (t FindPurchasesTool) Execute(ctx context.Context, call sharedModel.ToolCall) (*sharedModel.ToolResult, error) {
	var args findPurchasesArgs
	if len(call.Arguments) > 0 {
		if err := decodeToolArgs(findPurchasesToolName, call.Arguments, &args); err != nil {
			return nil, err
		}
	}
	userID, err := utils.UserIDFromContext(ctx)
	if err != nil {
		return nil, err
	}
	today := memory.Day(t.now(), t.location)
	q := sharedModel.MemoryEpisodeSearch{BudgetID: utils.MustBudgetID(ctx), UserID: userID, Text: args.Item, Limit: args.Limit}
	if q.Limit <= 0 {
		q.Limit = findPurchasesDefaultLimit
	}
	q.Limit = min(q.Limit, findPurchasesMaxLimit)
	switch args.Order {
	case "", "best_match":
	case "newest":
		q.Order = sharedModel.MemoryOrderNewest
	case "oldest":
		q.Order = sharedModel.MemoryOrderOldest
	default:
		return nil, errs.New(errs.CodeInvalidArgument, "order must be best_match, newest or oldest; got %q", args.Order)
	}

	// The newest is picked from the best matches, so there must be some to pick
	// from: asked for one, the search would return the best match, however old.
	if q.Text != "" && q.Order != "" {
		q.Limit = max(q.Limit, findPurchasesDefaultLimit)
	}

	var result findPurchasesResult
	if args.Period != "" {
		if args.From != "" || args.To != "" {
			return nil, errs.New(errs.CodeInvalidArgument, "give either period, or from and to")
		}
		from, to, ok := memory.Period(args.Period, today)
		if !ok {
			return nil, errs.New(errs.CodeInvalidArgument, "unknown period %q; use one of %s", args.Period, strings.Join(memory.PeriodNames, ", "))
		}
		q.From, q.To = &from, &to
	}
	for _, day := range []struct {
		name, value string
		into        **time.Time
	}{{"from", args.From, &q.From}, {"to", args.To, &q.To}} {
		if day.value == "" {
			continue
		}
		parsed, err := time.Parse(time.DateOnly, day.value)
		if err != nil {
			return nil, errs.New(errs.CodeInvalidArgument, "%s must be a date like 2026-04-30", day.name)
		}
		*day.into = &parsed
	}
	if q.From != nil && q.To != nil && q.From.After(*q.To) {
		return nil, errs.New(errs.CodeInvalidArgument, "from is after to")
	}
	if q.From != nil {
		result.From = q.From.Format(time.DateOnly)
	}
	if q.To != nil {
		result.To = q.To.Format(time.DateOnly)
	}

	found, err := t.purchases.Episodes(ctx, q)
	if err != nil {
		return nil, errs.Wrap(errs.CodeToolExecuteFail, "failed to execute find_purchases", err)
	}
	result.Purchases = make([]purchaseRow, len(found))
	for i, e := range found {
		result.Purchases[i] = purchaseRow{
			Date: e.HappenedOn.Format("2 January 2006"), DaysAgo: int(today.Sub(e.HappenedOn).Hours() / 24),
			DateFrom: string(e.DatedBy), Bought: e.Summary,
		}
	}
	if err := t.addRecords(ctx, q, found, result.Purchases); err != nil {
		return nil, errs.Wrap(errs.CodeToolExecuteFail, "failed to execute find_purchases", err)
	}
	if q.From != nil || q.To != nil {
		// Without this a small model answers "when did I last buy it" from a
		// search of one month.
		result.Note = "Only these days were searched. If the user also asks about any other time, such as when they last bought something, search again for that. "
	}
	if q.Text != "" && len(found) > 0 {
		// Said with the results as well as in the description. Told only there,
		// Qwen 9B answered "snacks" with a café's ramen and the milk.
		result.Note += fmt.Sprintf("These are the closest purchases, not all of them %[1]q. Go through the items one by one and name only those that are %[1]q, leaving out the rest of the same receipt. "+
			"A purchase whose category is for eating out is a meal at that place, not something bought from a shop: leave it out unless the user asked about meals or that food.", q.Text)
	}
	if len(found) == 0 {
		result.Note += "No receipt read by Pennywise matches. The user may have bought it without adding a receipt."
	}
	return compactToolResult(call, findPurchasesToolName, result)
}

// addRecords fills in how each purchase's payment is filed. It is looked up
// here, not remembered, so it is right after the user files it elsewhere.
func (t FindPurchasesTool) addRecords(ctx context.Context, q sharedModel.MemoryEpisodeSearch, found []sharedModel.MemoryEpisode, rows []purchaseRow) error {
	payments := map[uuid.UUID]int{}
	for i, e := range found {
		for _, fact := range e.Facts {
			if fact.Kind == sharedModel.MemoryFactTransaction {
				payments[fact.ID] = i
			}
		}
	}
	if len(payments) == 0 {
		return nil
	}
	records, err := t.records.Purchases(ctx, q.BudgetID, q.UserID, slices.Collect(maps.Keys(payments)))
	if err != nil {
		return err
	}
	for _, r := range records {
		row := &rows[payments[r.TransactionID]]
		row.TransactionID, row.Payee = shortID(r.TransactionID), r.Payee
		categories := slices.DeleteFunc(slices.Clone(r.Categories), sharedModel.IsUncategorized)
		row.Category = strings.Join(categories, ", ")
		if len(r.Items) > 0 {
			row.Bought = ""
		}
		if len(r.Categories) < 2 {
			for _, it := range r.Items {
				row.Items = append(row.Items, memory.ThingBought(it.What, it.Name))
			}
			// The receipt's own suggestion for an item goes by what it is, so it
			// would call a restaurant's noodles groceries.
			continue
		}
		row.ByCategory = map[string][]string{}
		for _, it := range r.Items {
			category := it.Category
			if category == "" {
				category = "no category"
			}
			row.ByCategory[category] = append(row.ByCategory[category], memory.ThingBought(it.What, it.Name))
		}
	}
	return nil
}

func (t FindPurchasesTool) GetNormalizedName(isDone bool) string {
	if isDone {
		return "Looked through your receipts"
	}
	return "Looking through your receipts..."
}

func (t FindPurchasesTool) Normalize(call sharedModel.ToolCall, result json.RawMessage) (*sharedModel.ToolResultNormalized, error) {
	var toolResult sharedModel.ToolResult
	if err := json.Unmarshal(result, &toolResult); err != nil {
		return nil, errs.Wrap(errs.CodeInternalError, "parse find_purchases normalized result", err)
	}
	var found struct {
		Purchases listLength `json:"purchases"`
	}
	for _, block := range toolResult.Content {
		if block.Type == "text" && strings.TrimSpace(block.Text) != "" {
			if err := json.Unmarshal([]byte(block.Text), &found); err != nil {
				return nil, errs.Wrap(errs.CodeInternalError, "parse find_purchases result", err)
			}
			break
		}
	}
	return &sharedModel.ToolResultNormalized{
		DisplayName: t.GetNormalizedName(true),
		Summary:     "Found " + pluralizeCount(int(found.Purchases), "purchase", "purchases"),
	}, nil
}
