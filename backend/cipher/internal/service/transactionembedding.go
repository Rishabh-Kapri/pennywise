package service

import (
	"context"
	"strings"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

type TransactionEmbeddingRequest struct {
	RawBankText string  `json:"rawBankText"`
	Amount      float64 `json:"amount"`
}

type TransactionEmbeddingResponse struct {
	MatchString   string `json:"matchString"`
	EmbeddingText string `json:"embeddingText"`
	Embedding     string `json:"embedding"`
}

// TransactionEmbedder makes what is stored for a transaction, so later ones
// like it are found.
type TransactionEmbedder struct {
	Emails   *EmailExtractor
	Embedder *BudgetEmbedder
}

func (t *TransactionEmbedder) GenerateTransactionEmbedding(
	ctx context.Context,
	req TransactionEmbeddingRequest,
) (*TransactionEmbeddingResponse, error) {
	utils.MustBudgetID(ctx)

	if strings.TrimSpace(req.RawBankText) == "" {
		return nil, errs.New(errs.CodeInvalidArgument, "rawBankText is required")
	}

	// Go through the provider chain rather than straight to ollama, like every
	// other extraction in the pipeline: this runs when the user approves or
	// corrects a transaction, and a local ollama outage used to silently cost
	// them the learned payee rule while ingestion itself carried on fine.
	extracted, err := t.Emails.ExtractEmailData(ctx, ExtractEmailDataRequest{EmailHtml: req.RawBankText})
	if err != nil {
		return nil, errs.Wrap(errs.CodeInternalError, "extract transaction embedding text", err)
	}

	keys := MatchKeysFor(extracted.Merchant, req.Amount)
	if keys.MerchantName == "" {
		return nil, errs.New(errs.CodeInvalidArgument, "merchant name could not be extracted")
	}

	embedding, _, err := t.Embedder.embed(ctx, keys.EmbeddingText)
	if err != nil {
		return nil, errs.Wrap(errs.CodeInternalError, "generate transaction embedding", err)
	}

	return &TransactionEmbeddingResponse{
		MatchString:   keys.MatchString,
		EmbeddingText: keys.EmbeddingText,
		Embedding:     sharedModel.FormatVector(embedding),
	}, nil
}
