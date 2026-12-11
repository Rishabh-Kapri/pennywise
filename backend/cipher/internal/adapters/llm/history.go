package llmAdapter

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/categorymatch"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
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

// businessWords mark a name as a business, not a person.
var businessWords = func() map[string]bool {
	words := map[string]bool{}
	for _, w := range strings.Fields(`PVT PRIVATE LTD LIMITED LLP INC CORP CORPORATION COMPANY CO SERVICES SERVICE
		SOLUTIONS TECHNOLOGIES TECHNOLOGY TECH STORE STORES MART SHOP SHOPPE ENTERPRISES ENTERPRISE TRADERS TRADING
		AGENCY AGENCIES FOODS FOOD RESTAURANT CAFE HOTEL HOTELS MEDICAL MEDICALS PHARMA PHARMACY CHEMIST CHEMISTS
		HOSPITAL CLINIC BAKERY BAKERS SWEETS GENERAL KIRANA SUPERMARKET PETROL FUEL FUELS MOTORS AUTOMOBILES CENTRE
		CENTER INDIA INTERNATIONAL GLOBAL RETAIL PAYMENTS PAYMENT BANK INSURANCE FINANCE MERCHANT QR STATION
		COLLECTION FASHION ELECTRONICS MOBILES TRAVELS TOURS LOGISTICS VENTURES INDUSTRIES DAIRY FRUITS VEGETABLES`) {
		words[w] = true
	}
	return words
}()

var (
	// merchantVPA marks a VPA a payment company issued to a business.
	merchantVPA = regexp.MustCompile(`(?i)(paytmqr|bharatpe|razorpay|payu|cashfree|pinelabs|ezetap|mswipe|merchant|^gpay-|\.rzp|billdesk)`)
	// personalVPA is a phone number, or a PhonePe or Google Pay handle people
	// get for themselves.
	personalVPA = regexp.MustCompile(`(?i)^(\d{10}|q\d{6,}|[a-z][a-z0-9._-]*)@(ybl|ibl|axl|okaxis|oksbi|okhdfcbank|okicici|paytm|apl|yapl|upi|ptyes|ptaxis|pthdfc|ptsbi|naviaxis|fam|jupiteraxis|slice|superyes)$`)
	nameWord    = regexp.MustCompile(`^[A-Z]+\.?$`)
)

// looksLikePerson reports whether a UPI payment went to a person rather than
// a business, from the name the bank gave and the VPA. Drivers, vendors with
// their own QR and friends all count. Unsure is no.
func looksLikePerson(merchant, vpa string) bool {
	merchant = strings.TrimSpace(merchant)
	if strings.Contains(merchant, "@") {
		// A UPI source keeps its VPA as the merchant.
		vpa, merchant = merchant, ""
	}
	vpa = strings.TrimSpace(vpa)
	if vpa != "" {
		if merchantVPA.MatchString(vpa) {
			return false
		}
		if merchant == "" {
			return personalVPA.MatchString(vpa)
		}
	}
	words := strings.Fields(strings.ToUpper(merchant))
	if len(words) == 0 || len(words) > 4 {
		return false
	}
	for _, w := range words {
		if !nameWord.MatchString(w) || businessWords[strings.TrimSuffix(w, ".")] {
			return false
		}
	}
	return true
}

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
	if !upi || !looksLikePerson(e.Merchant, e.VPA) {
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
	gap := a - b
	if gap < 0 {
		gap = -gap
	}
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
		if !offered || !looksLikePerson(p.Merchant, p.VPA) || namedAfter(p.PayeeName, p) {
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
		if x.count != y.count {
			return y.count - x.count
		}
		return y.sameTime - x.sameTime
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
