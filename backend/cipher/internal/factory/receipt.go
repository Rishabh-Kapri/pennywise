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
	// Email reads a receipt that came by email, on the owner's own server only.
	Email(ctx context.Context, budgetID uuid.UUID) (ports.EmailedReceiptReader, error)
	// WithModel picks the model of one step, for what is built under its ctx.
	WithModel(ctx context.Context, budgetID uuid.UUID, stepID pipeline.StepID, modelID uuid.UUID) (context.Context, error)
}

type receiptPipeline struct{ stepSource }

type receiptModel interface {
	ports.BillReader
	ports.EmailedReceiptReader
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
	emailedReceiptReaders = builders[ports.EmailedReceiptReader]{
		"llm": func(d Deps, a pipeline.Attempt) (ports.EmailedReceiptReader, error) { return d.receiptLLM(a) },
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

func (p receiptPipeline) Email(ctx context.Context, budgetID uuid.UUID) (ports.EmailedReceiptReader, error) {
	return buildStep(ownServerOnly(ctx), p.stepSource, budgetID, pipeline.StepReceiptRead, emailedReceiptReaders,
		func(links []chainLink[ports.EmailedReceiptReader]) ports.EmailedReceiptReader {
			return emailedReceiptChain{links}
		})
}

type emailedReceiptChain struct {
	links []chainLink[ports.EmailedReceiptReader]
}

func (c emailedReceiptChain) ReadReceipt(ctx context.Context, pages [][]byte) (sharedModel.Receipt, error) {
	return firstSuccess(ctx, pipeline.StepReceiptRead, c.links, func(link ports.EmailedReceiptReader) (sharedModel.Receipt, error) {
		return link.ReadReceipt(ctx, pages)
	})
}

func (c emailedReceiptChain) ReadReceiptText(ctx context.Context, text string) (sharedModel.Receipt, error) {
	return firstSuccess(ctx, pipeline.StepReceiptRead, c.links, func(link ports.EmailedReceiptReader) (sharedModel.Receipt, error) {
		return link.ReadReceiptText(ctx, text)
	})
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
