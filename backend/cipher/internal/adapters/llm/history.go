package llmAdapter

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/categorymatch"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/privacy"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils/narration"
	"github.com/google/uuid"
)

// PastPayments is where predict reads the budget's earlier UPI payments.
type PastPayments interface {
	PastUPIPayments(ctx context.Context, q sharedModel.PastPaymentQuery) ([]sharedModel.PastPayment, error)
}

const (
	// historyMonths is how far back past payments count.
	historyMonths = 6
	// historyBand is how far an earlier amount may be from this one: ±50%.
	historyBand = 0.5
	// historyGroups is the most payee and category pairs the prompt lists.
	historyGroups = 5
	// sameTimeOfDay is how far apart two clock times may be and count as the
	// same time of day.
	sameTimeOfDay = 2 * time.Hour
	// historyMaxConfidence keeps a guess made with history below what the API
	// learns from on its own (minLearnConfidence, 0.8): the same amount paid to
	// a stranger isn't proof, so a person approves it first.
	historyMaxConfidence = 0.75
)

// historyGroup is one payee and category earlier payments to people went to.
type historyGroup struct {
	payee    string
	category string // the budget's name for it
	shown    string // the same category as the prompt lists it
	count    int
	sameTime int // of count, those at about this payment's time of day
}

// paymentHistory is what earlier payments to people were for, most common first.
type paymentHistory []historyGroup

// loadHistory groups earlier UPI payments to people of a similar amount. It is
// empty when e isn't a payment to a person or there were none.
func (a *adapter) loadHistory(
	ctx context.Context,
	budgetID uuid.UUID,
	categories []sharedModel.CategorySimplified,
	e ports.ExtractedEntities,
) paymentHistory {
	amount := math.Abs(e.Amount)
	if a.cfg.History == nil || e.Direction == "credit" || amount == 0 {
		return nil
	}
	upi := strings.EqualFold(e.Channel, "UPI") || strings.Contains(e.VPA, "@")
	if !upi || !privacy.LooksLikePerson(e.Merchant, e.VPA) {
		return nil
	}
	past, err := a.cfg.History.PastUPIPayments(ctx, sharedModel.PastPaymentQuery{
		BudgetID:  budgetID,
		MinAmount: amount * (1 - historyBand),
		MaxAmount: amount * (1 + historyBand),
		Since:     time.Now().AddDate(0, -historyMonths, 0),
	})
	if err != nil {
		// History only sharpens the guess; predict goes on without it.
		logger.Logger(ctx).Warn("past payments not loaded", "error", err)
		return nil
	}
	return groupHistory(past, categorymatch.PromptNames(categories), clockOf(e.Timestamp))
}

// clockOf is when in the day a payment was made, or nil when only its date is known.
func clockOf(at time.Time) *time.Duration {
	if at.IsZero() {
		return nil
	}
	// A bare date is midnight, in whichever zone it was read.
	midnight := func(t time.Time) bool { return t.Hour() == 0 && t.Minute() == 0 && t.Second() == 0 }
	local := at.In(narration.BankZone)
	if midnight(local) || midnight(at.UTC()) {
		return nil
	}
	d := time.Duration(local.Hour())*time.Hour + time.Duration(local.Minute())*time.Minute
	return &d
}

func closeInTime(a, b time.Duration) bool {
	gap := (a - b).Abs()
	return gap <= sameTimeOfDay || 24*time.Hour-gap <= sameTimeOfDay
}

// namedAfter reports whether a payee is just who the bank said was paid
// ("SWIGGY" saved as Swiggy, "RAMESH KUMAR" as Ramesh). Such a payment says
// nothing about a different person, unlike "SURESH KUMAR" saved as Cabs.
func namedAfter(payee string, p sharedModel.PastPayment) bool {
	compact := func(s string) string {
		return strings.ReplaceAll(strings.ToUpper(categorymatch.CleanName(s)), " ", "")
	}
	name := compact(payee)
	for _, said := range []string{p.Merchant, p.VPA} {
		said, _, _ = strings.Cut(said, "@")
		if said = compact(said); said != "" && (strings.Contains(said, name) || strings.Contains(name, said)) {
			return true
		}
	}
	return false
}

// groupHistory counts past by payee and category. names are the categories on
// offer as the prompt lists them; payments in any other are left out.
func groupHistory(past []sharedModel.PastPayment, names map[string]string, clock *time.Duration) paymentHistory {
	index := map[[2]string]int{}
	var groups paymentHistory
	for _, p := range past {
		shown, offered := names[p.CategoryName]
		if !offered || !privacy.LooksLikePerson(p.Merchant, p.VPA) || namedAfter(p.PayeeName, p) {
			continue
		}
		key := [2]string{p.PayeeName, p.CategoryName}
		i, seen := index[key]
		if !seen {
			i = len(groups)
			index[key] = i
			groups = append(groups, historyGroup{payee: p.PayeeName, category: p.CategoryName, shown: shown})
		}
		groups[i].count++
		if clock != nil && p.OccurredAt != nil {
			if theirs := clockOf(*p.OccurredAt); theirs != nil && closeInTime(*clock, *theirs) {
				groups[i].sameTime++
			}
		}
	}
	slices.SortStableFunc(groups, func(x, y historyGroup) int {
		return cmp.Or(y.count-x.count, y.sameTime-x.sameTime)
	})
	return groups[:min(len(groups), historyGroups)]
}

// prompt is the history as the model reads it, or "" when there is none. The
// wording was tried against qwen3.5:9b: asked to copy the payee too, it kept
// the person's name about half the time, so apply does that instead.
func (h paymentHistory) prompt() string {
	if len(h) == 0 {
		return ""
	}
	total := 0
	for _, g := range h {
		total += g.count
	}
	var b strings.Builder
	fmt.Fprintf(&b, "\n\nPAYEE HISTORY\nOf the user's last %d UPI payments to people for a similar amount:\n", total)
	for i, g := range h {
		fmt.Fprintf(&b, "%d. %d went to %q, category %q", i+1, g.count, g.payee, g.shown)
		if g.sameTime > 0 {
			fmt.Fprintf(&b, " (%d at about this time of day)", g.sameTime)
		}
		b.WriteString("\n")
	}
	b.WriteString("If the merchant is a person and the message does not say what the payment was for, " +
		"set suggestedTag to the category of line 1. If the merchant is a business, or the message says " +
		"what it was for, ignore this history.\n")
	return b.String()
}

// apply gives a payment to a person the payee its category had in the history,
// so every driver is the budget's one ride payee. A prediction for a business,
// or in a category the history doesn't have, is left as it is.
func (h paymentHistory) apply(result ports.PredictionResult, businessType string) ports.PredictionResult {
	kind := strings.ToLower(businessType)
	if !strings.Contains(kind, "person") && !strings.Contains(kind, "individual") {
		return result
	}
	for _, g := range h {
		if g.category == result.CategoryName {
			result.PayeeName = g.payee
			result.Confidence = min(result.Confidence, historyMaxConfidence)
			return result
		}
	}
	return result
}

// pastShown is what the prompt says of earlier payments.
func pastShown(c merchantChoices, h paymentHistory, amount float64) ports.PastShown {
	size := math.Abs(amount)
	out := ports.PastShown{From: size * (1 - historyBand), To: size * (1 + historyBand), Months: historyMonths}
	for _, p := range c {
		if p.Applies != sharedModel.MemoryOnce {
			out.Choices = append(out.Choices, p.MemoryPast)
		}
	}
	for _, g := range h {
		out.People = append(out.People, ports.PeopleShown{Payee: g.payee, Category: g.category, Payments: g.count, SameTime: g.sameTime})
	}
	return out
}
