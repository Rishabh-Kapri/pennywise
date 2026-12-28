package factory

import (
	"context"

	receiptAdapter "github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/adapters/receipt"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/pipeline"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/privacy"
	"github.com/google/uuid"
)

// ReceiptPipeline builds the models for receipt.json's steps.
type ReceiptPipeline interface {
	Read(ctx context.Context, budgetID uuid.UUID) (ports.ReceiptReader, error)
	Sort(ctx context.Context, budgetID uuid.UUID) (ports.ReceiptSorter, error)
	// Bill reads a bill's PDF with the read step's model.
	Bill(ctx context.Context, budgetID uuid.UUID) (ports.BillReader, error)
}

type receiptPipeline struct{ stepSource }

type receiptModel interface {
	ports.BillReader
	ports.ReceiptReader
	ports.ReceiptSorter
}

var (
	receiptReaders = builders[ports.ReceiptReader]{
		"llm": func(d Deps, a pipeline.Attempt) (ports.ReceiptReader, error) { return d.receiptLLM(a) },
	}
	billReaders = builders[ports.BillReader]{
		"llm": func(d Deps, a pipeline.Attempt) (ports.BillReader, error) {
			// A bill has the owner's name and address on it. Allowing a cloud
			// model for receipts doesn't allow this.
			if !a.Model.Local() {
				return nil, privacy.ErrNotRebuilt
			}
			return d.receiptLLM(a)
		},
	}
	receiptSorters = builders[ports.ReceiptSorter]{
		"llm": func(d Deps, a pipeline.Attempt) (ports.ReceiptSorter, error) { return d.receiptLLM(a) },
	}
)

// receiptLLM reads and sorts receipts with the owner's chat model.
func (d Deps) receiptLLM(attempt pipeline.Attempt) (receiptModel, error) {
	client, err := d.Clients.ResolveLLM(*attempt.Model)
	if err != nil {
		return nil, err
	}
	return receiptAdapter.New(receiptAdapter.Config{
		Client:      client,
		Provider:    string(attempt.Model.Provider),
		Model:       attempt.Model.Slug,
		MaxTokens:   attempt.MaxTokens,
		CallTimeout: d.LLMCallTimeout,
	}), nil
}

func NewReceiptPipeline(deps Deps) (ReceiptPipeline, error) {
	steps, err := loadPipeline(pipeline.ReceiptPipeline, deps)
	if err != nil {
		return nil, err
	}
	return receiptPipeline{steps}, nil
}

// Read returns the reader for this budget's read step.
func (p receiptPipeline) Read(ctx context.Context, budgetID uuid.UUID) (ports.ReceiptReader, error) {
	return buildStep(ctx, p.stepSource, budgetID, pipeline.StepReceiptRead, receiptReaders,
		func(links []chainLink[ports.ReceiptReader]) ports.ReceiptReader { return receiptReadChain{links} })
}

// Sort returns the sorter for this budget's categorize step.
func (p receiptPipeline) Sort(ctx context.Context, budgetID uuid.UUID) (ports.ReceiptSorter, error) {
	return buildStep(ctx, p.stepSource, budgetID, pipeline.StepReceiptCategorize, receiptSorters,
		func(links []chainLink[ports.ReceiptSorter]) ports.ReceiptSorter { return receiptSortChain{links} })
}

func (p receiptPipeline) Bill(ctx context.Context, budgetID uuid.UUID) (ports.BillReader, error) {
	return buildStep(ctx, p.stepSource, budgetID, pipeline.StepReceiptRead, billReaders,
		func(links []chainLink[ports.BillReader]) ports.BillReader { return billReadChain{links} })
}

type billReadChain struct {
	links []chainLink[ports.BillReader]
}

func (c billReadChain) ReadBill(ctx context.Context, pages [][]byte, text string) (sharedModel.BillNotice, error) {
	return firstSuccess(ctx, pipeline.StepReceiptRead, c.links, func(link ports.BillReader) (sharedModel.BillNotice, error) {
		return link.ReadBill(ctx, pages, text)
	})
}

type receiptReadChain struct {
	links []chainLink[ports.ReceiptReader]
}

func (c receiptReadChain) ReadReceipt(ctx context.Context, pages [][]byte) (sharedModel.Receipt, error) {
	return firstSuccess(ctx, pipeline.StepReceiptRead, c.links, func(link ports.ReceiptReader) (sharedModel.Receipt, error) {
		return link.ReadReceipt(ctx, pages)
	})
}

type receiptSortChain struct {
	links []chainLink[ports.ReceiptSorter]
}

func (c receiptSortChain) SortReceipt(ctx context.Context, r sharedModel.Receipt, categories []sharedModel.CategorySimplified, known []string) (sharedModel.Receipt, error) {
	return firstSuccess(ctx, pipeline.StepReceiptCategorize, c.links, func(link ports.ReceiptSorter) (sharedModel.Receipt, error) {
		return link.SortReceipt(ctx, r, categories, known)
	})
}

func (c receiptSortChain) SortLikeBefore(
	ctx context.Context, items []sharedModel.ReceiptItem, categories []sharedModel.CategorySimplified, past []ports.PastAnswer,
) ([]ports.ReceiptPick, error) {
	return firstSuccess(ctx, pipeline.StepReceiptCategorize, c.links, func(link ports.ReceiptSorter) ([]ports.ReceiptPick, error) {
		return link.SortLikeBefore(ctx, items, categories, past)
	})
}
