package worker

import (
	"context"
	"encoding/json"
	"errors"

	receiptAdapter "github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/adapters/receipt"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/factory"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/llmusage"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/jobrunner"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
)

// ReceiptDeps are what receipt.read runs with.
type ReceiptDeps struct {
	Pipeline   factory.ReceiptPipeline
	Categories repository.CategoryRepository
	Reads      repository.ReceiptReadRepository
	// File fetches a document of the transaction's reading. The API gives only
	// what the person who asked can open.
	File func(ctx context.Context, transactionID, documentID uuid.UUID) ([]byte, error)
}

// receiptRead handles model.JobTypeReceiptRead: it reads the documents, picks
// a category for each item and saves the reading. A failure is saved too, so
// the user hears of it without waiting for the retries; one that succeeds
// replaces it. The job's own result is only a count: jobs are kept.
func receiptRead(deps ReceiptDeps) jobrunner.HandlerFunc {
	return func(ctx context.Context, j *job.Job) (json.RawMessage, error) {
		ctx, budgetID, err := jobrunner.BudgetContext(ctx, j)
		if err != nil {
			return nil, err
		}
		p, err := jobrunner.DecodePayload[model.ReceiptReadPayload](j)
		if err != nil {
			return nil, err
		}
		receipt, err := readReceipt(withJobProgress(ctx), deps, budgetID, p)
		if err != nil {
			if ctx.Err() == nil {
				if saveErr := deps.Reads.Finish(ctx, budgetID, p.TransactionID, j.ID, nil, receiptProblem(err)); saveErr != nil {
					logger.Logger(ctx).Warn("couldn't save why the receipt wasn't read", "error", saveErr)
				}
			}
			return nil, err
		}
		if err := deps.Reads.Finish(ctx, budgetID, p.TransactionID, j.ID, &receipt, ""); err != nil {
			return nil, err
		}
		return jobrunner.EncodeResult(map[string]any{"items": len(receipt.Items)})
	}
}

func readReceipt(ctx context.Context, deps ReceiptDeps, budgetID uuid.UUID, p model.ReceiptReadPayload) (model.Receipt, error) {
	// Both models first: no point reading what can't be sorted.
	reader, err := deps.Pipeline.Read(ctx, budgetID)
	if err != nil {
		return model.Receipt{}, err
	}
	sorter, err := deps.Pipeline.Sort(ctx, budgetID)
	if err != nil {
		return model.Receipt{}, err
	}
	files := make([][]byte, len(p.DocumentIDs))
	for i, id := range p.DocumentIDs {
		if files[i], err = deps.File(ctx, p.TransactionID, id); err != nil {
			return model.Receipt{}, err
		}
	}
	pages, err := receiptAdapter.Pages(ctx, files)
	if err != nil {
		return model.Receipt{}, err
	}
	jobrunner.ReportProgress(ctx, job.Progress{Message: "reading the receipt"})
	receipt, err := reader.ReadReceipt(llmusage.WithPurpose(ctx, model.LLMPurposeReceiptRead), pages)
	if err != nil {
		return model.Receipt{}, err
	}
	all, err := deps.Categories.GetAllSimplified(ctx, budgetID)
	if err != nil {
		return model.Receipt{}, err
	}
	categories := make([]model.CategorySimplified, 0, len(all))
	for _, c := range all {
		if !model.IsUncategorized(c.Name) {
			categories = append(categories, c)
		}
	}
	jobrunner.ReportProgress(ctx, job.Progress{Message: "choosing categories"})
	return sorter.SortReceipt(llmusage.WithPurpose(ctx, model.LLMPurposeReceiptCategorize), receipt, categories)
}

// receiptProblem says what went wrong in words for the user. Only messages
// written for them are passed on.
func receiptProblem(err error) string {
	var e *errs.Error
	if errors.As(err, &e) && e.Code == errs.CodeInvalidArgument {
		return e.Message
	}
	if errs.HasCode(err, errs.CodeAIProviderNotConfigured) || errs.HasCode(err, errs.CodeAIModelNotAllowed) {
		return "No AI model is set up for receipts. Add one that can see pictures in Settings → AI, or allow one of yours in its privacy settings."
	}
	return "The receipt couldn't be read. Check that the model for receipts in Settings → AI is running and can see pictures, then try again."
}
