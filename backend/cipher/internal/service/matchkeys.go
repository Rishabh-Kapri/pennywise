package service

import (
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// MatchKeys are what a merchant is found by: payee rules by MatchString (the
// UPI handle, else the name), stored embeddings by EmbeddingText.
type MatchKeys struct {
	MerchantName  string
	MatchString   string
	EmbeddingText string
}

// MatchKeysFor builds the keys of what is stored (GenerateTransactionEmbedding,
// cmd/backfill).
func MatchKeysFor(merchant string, amount float64) MatchKeys {
	upiText, merchantName := utils.CleanUPIText(merchant)
	merchantName = utils.CleanMerchantString(merchantName)
	transactionType := "debit"
	if amount > 0 {
		transactionType = "credit"
	}
	matchString := upiText
	if matchString == "" {
		matchString = merchantName
	}
	return MatchKeys{
		MerchantName:  merchantName,
		MatchString:   matchString,
		EmbeddingText: transactionType + " " + merchantName,
	}
}
