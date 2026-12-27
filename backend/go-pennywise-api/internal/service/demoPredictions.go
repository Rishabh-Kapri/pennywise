package service

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"time"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

// demoPredictionSpec describes how the classifier "saw" transactions of a
// given payee: which pipeline stage matched (rule/vector/LLM), what was
// extracted from the bank email, and how confident it was.
type demoPredictionSpec struct {
	source    model.PredictionSource
	merchant  string // extracted merchant string from the email
	handle    string // UPI handle / narration in the email text
	category  string // predicted category name
	payeeConf float64
	catConf   float64
	reasoning string // LLM only
}

func demoPredictionSpecs() map[string]demoPredictionSpec {
	return map[string]demoPredictionSpec{
		// matched by the seeded payee rules → RULE, full confidence
		"Swiggy":       {source: model.PredictionSourceRule, merchant: "SWIGGY", handle: "swiggy@icici", category: "Dining Out", payeeConf: 1, catConf: 1},
		"Zomato":       {source: model.PredictionSourceRule, merchant: "ZOMATO LTD", handle: "zomato-order@paytm", category: "Dining Out", payeeConf: 1, catConf: 1},
		"Netflix":      {source: model.PredictionSourceRule, merchant: "NETFLIX ENTERTAINMENT", handle: "netflix@hdfcbank", category: "Subscriptions", payeeConf: 1, catConf: 1},
		"Cult Fitness": {source: model.PredictionSourceRule, merchant: "CULTFIT HEALTHCARE", handle: "cult.fit@hdfcbank", category: "Gym", payeeConf: 1, catConf: 1},
		// matched by embedding similarity to past transactions → VECTOR
		"BigBasket":         {source: model.PredictionSourceVector, merchant: "BIGBASKET BANGALORE", handle: "bigbasket.supermart@ybl", category: "Groceries", payeeConf: 0.93, catConf: 0.91},
		"Blue Tokai Coffee": {source: model.PredictionSourceVector, merchant: "BLUE TOKAI COFFEE ROASTERS", handle: "blue tokai coffee@icici", category: "Coffee", payeeConf: 0.89, catConf: 0.87},
		"Uber":              {source: model.PredictionSourceVector, merchant: "UBER INDIA SYSTEMS", handle: "uber india rides@paytm", category: "Cab & Metro", payeeConf: 0.9, catConf: 0.86},
		// no rule or vector match → LLM classification with reasoning
		"Amazon": {
			source: model.PredictionSourceLLM, merchant: "AMAZON PAY INDIA", handle: "amazonpay@apl", category: "Shopping",
			payeeConf: 0.84, catConf: 0.78,
			reasoning: "The narration 'AMAZON PAY INDIA' maps to the existing payee 'Amazon'. Past Amazon transactions in this budget are categorized as Shopping, and the amount is consistent with a retail purchase rather than a subscription.",
		},
		"Apollo Pharmacy": {
			source: model.PredictionSourceLLM, merchant: "APOLLO PHARMACY", handle: "apollopharmacy@ybl", category: "Medical",
			payeeConf: 0.88, catConf: 0.82,
			reasoning: "The merchant 'APOLLO PHARMACY' is a pharmacy chain, so the transaction is classified under Medical. The payee 'Apollo Pharmacy' already exists in this budget.",
		},
		"Indian Oil": {
			source: model.PredictionSourceLLM, merchant: "IOCL PETROL PUMP", handle: "iocl.fuel@sbi", category: "Fuel",
			payeeConf: 0.8, catConf: 0.75,
			reasoning: "The narration 'IOCL PETROL PUMP' refers to an Indian Oil fuel station. The amount matches typical fuel spends for this budget, so it is categorized as Fuel.",
		},
		// classifier could not decide → UNCATEGORIZED, user fixed it manually
		"Tata Power": {source: model.PredictionSourceUncategorized, merchant: "TATA POWER MUMBAI", handle: "tatapower.bill@payu", payeeConf: 0.42},
	}
}

// demoPredictionCorrections marks the first prediction of a payee as
// user-corrected: the classifier predicted the wrong category and the user
// fixed it, which feeds the accuracy stats on the AI settings page.
func demoPredictionCorrections() map[string]string {
	return map[string]string{
		"Amazon":     "Entertainment", // predicted Entertainment, user corrected to Shopping
		"Indian Oil": "Cab & Metro",   // predicted Cab & Metro, user corrected to Fuel
	}
}

// seedPredictionRow is a cipher_predictions row ready for bulk COPY.
type seedPredictionRow struct {
	txnID               uuid.UUID
	emailText           string
	reasoning           *string
	metadata            json.RawMessage
	amount              float64
	extractedAccount    string
	extractedMerchant   string
	predictedPayeeID    *uuid.UUID
	predictedCategoryID *uuid.UUID
	payeeConf           *float64
	catConf             *float64
	source              model.PredictionSource
	hasUserCorrected    bool
	actualPayeeID       *uuid.UUID
	actualCategoryID    *uuid.UUID
	createdAt           time.Time
}

// buildDemoPredictionRows attaches a cipher prediction to every seeded
// transaction whose payee has a prediction spec, simulating what the email
// parsing pipeline would have produced.
func buildDemoPredictionRows(
	txnRows []seedTxnRow,
	payeeIDs, accountIDs, categoryIDs map[string]uuid.UUID,
) ([]seedPredictionRow, error) {
	payeeNames := map[uuid.UUID]string{}
	for name, id := range payeeIDs {
		payeeNames[id] = name
	}
	accountNames := map[uuid.UUID]string{}
	for name, id := range accountIDs {
		accountNames[id] = name
	}
	maskedAccounts := map[string]string{
		demoCheckingAccount:   "HDFC Bank XX4523",
		demoSavingsAccount:    "SBI XX9034",
		demoCreditCardAccount: "ICICI Credit Card XX8811",
	}
	specs := demoPredictionSpecs()
	corrections := demoPredictionCorrections()

	rng := rand.New(rand.NewSource(7))
	corrected := map[string]bool{}
	var rows []seedPredictionRow
	for _, txn := range txnRows {
		payeeName := payeeNames[txn.payeeID]
		spec, ok := specs[payeeName]
		if !ok {
			continue
		}
		payeeID := txn.payeeID
		date, err := time.Parse("2006-01-02", txn.date)
		if err != nil {
			return nil, fmt.Errorf("demo seed; invalid txn date %q: %w", txn.date, err)
		}

		row := seedPredictionRow{
			txnID:             txn.id,
			amount:            -txn.amount,
			extractedAccount:  maskedAccounts[accountNames[txn.accountID]],
			extractedMerchant: spec.merchant,
			source:            spec.source,
			createdAt:         date.Add(time.Duration(9+rng.Intn(10)) * time.Hour),
			emailText: fmt.Sprintf(
				"Dear Customer, INR %.2f has been debited from %s for a payment to VPA %s (%s) on %s. Ref No %09d. If this was not you, please call your bank immediately.",
				-txn.amount, maskedAccounts[accountNames[txn.accountID]], spec.handle, spec.merchant,
				date.Format("02-01-06"), rng.Intn(1_000_000_000),
			),
		}
		if spec.payeeConf > 0 {
			conf := spec.payeeConf
			row.payeeConf = &conf
		}
		if spec.reasoning != "" {
			reasoning := spec.reasoning
			row.reasoning = &reasoning
			row.metadata = json.RawMessage(fmt.Sprintf(
				`{"provider":"openrouter","model":"anthropic/claude-haiku-4.5","latencyMs":%d}`,
				800+rng.Intn(1200),
			))
		}

		switch spec.source {
		case model.PredictionSourceUncategorized:
			// classifier gave up: no predictions, user categorized it manually
			row.hasUserCorrected = true
			row.actualPayeeID = &payeeID
			actualCat, ok := categoryIDs["Electricity"]
			if !ok {
				return nil, fmt.Errorf("demo seed; category %q not found", "Electricity")
			}
			row.actualCategoryID = &actualCat
		default:
			row.predictedPayeeID = &payeeID
			predictedName := spec.category
			if wrong, hasCorrection := corrections[payeeName]; hasCorrection && !corrected[payeeName] {
				predictedName = wrong
			}
			predictedCat, ok := categoryIDs[predictedName]
			if !ok {
				return nil, fmt.Errorf("demo seed; category %q not found", predictedName)
			}
			row.predictedCategoryID = &predictedCat
			if spec.catConf > 0 {
				conf := spec.catConf
				row.catConf = &conf
			}
			if predictedName != spec.category {
				corrected[payeeName] = true
				row.hasUserCorrected = true
				row.actualPayeeID = &payeeID
				actualCat, ok := categoryIDs[spec.category]
				if !ok {
					return nil, fmt.Errorf("demo seed; category %q not found", spec.category)
				}
				row.actualCategoryID = &actualCat
			}
		}
		rows = append(rows, row)
	}
	return rows, nil
}
