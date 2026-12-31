package worker

import (
	"context"
	"errors"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/factory"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/llmusage"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/jobrunner"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/pipeline"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
)

// ReceiptDeps are what receipt.read runs with.
type ReceiptDeps struct {
	Pipeline   factory.ReceiptPipeline
	Pages      ports.ReceiptPages
	Categories repository.CategoryRepository
	Reads      repository.ReceiptReadRepository
	// File fetches a document of the transaction's reading. The API gives only
	// what the person who asked can open.
	File func(ctx context.Context, transactionID, documentID uuid.UUID) ([]byte, error)

	// Uploads are bills added on their own (payload UploadID), UploadFile
	// fetches one, and Broker queues receipt.save once it is read.
	Uploads    repository.ReceiptUploadRepository
	UploadFile func(ctx context.Context, id uuid.UUID) ([]byte, error)
	Broker     job.Broker

	// Memory files items the way people filed such things before, and
	// remembers what was bought.
	Memory ReceiptMemory
}

// receiptTurn is how often a reading nobody waits for looks whether it's its turn.
const receiptTurn = 20 * time.Second

// ReceiptMemory is the part of memory.Receipts the worker uses.
type ReceiptMemory interface {
	File(ctx context.Context, budgetID uuid.UUID, r model.Receipt, categories []model.CategorySimplified,
		again func(ctx context.Context, items []model.ReceiptItem, past []ports.PastAnswer) ([]ports.ReceiptPick, error)) (model.Receipt, error)
	Known(ctx context.Context, budgetID uuid.UUID) ([]string, error)
	Remember(ctx context.Context, budgetID, transactionID uuid.UUID) error
}

// receiptRemember handles model.JobTypeReceiptRemember.
func receiptRemember(deps ReceiptDeps) jobrunner.HandlerFunc {
	return jobrunner.ForBudget(func(ctx context.Context, _ *job.Job, budgetID uuid.UUID, p model.ReceiptRememberPayload) (any, error) {
		return nil, deps.Memory.Remember(ctx, budgetID, p.TransactionID)
	})
}

// receiptRead handles model.JobTypeReceiptRead: it reads the documents, picks
// a category for each item and saves the reading. A failure is saved too, so
// the user hears of it without waiting for the retries; one that succeeds
// replaces it. The job's own result is only a count: jobs are kept.
func receiptRead(deps ReceiptDeps) jobrunner.HandlerFunc {
	turn := make(chan struct{}, 1) // held by a reading nobody is waiting for
	return jobrunner.ForBudget(func(ctx context.Context, j *job.Job, budgetID uuid.UUID, p model.ReceiptReadPayload) (any, error) {
		saveNext := func() error {
			_, err := jobrunner.EnqueueNext(ctx, deps.Broker, j, model.JobTypeReceiptSave, model.QueuePennywise,
				model.JobTypeReceiptSave+":"+j.ID.String(), model.ReceiptSavePayload{UploadID: *p.UploadID})
			return err
		}
		if p.UploadID != nil {
			// An earlier attempt may have read it and only failed to queue this.
			u, err := deps.Uploads.Get(ctx, budgetID, *p.UploadID)
			if errors.Is(err, repository.ErrNotFound) {
				return nil, nil // discarded
			}
			if err != nil {
				return nil, err
			}
			if u.Receipt != nil && u.JobID != nil && *u.JobID == j.ID {
				return nil, saveNext()
			}
		} else {
			read, err := deps.Reads.Get(ctx, budgetID, p.TransactionID)
			if err != nil {
				return nil, err
			}
			if read == nil || read.JobID == nil || *read.JobID != j.ID {
				return nil, nil // the file was deleted, or a newer reading took over
			}
		}
		if p.Trigger != "" {
			select {
			case turn <- struct{}{}:
				defer func() { <-turn }()
			default:
				return nil, jobrunner.Later(errs.New(errs.CodeJobInvalidState, "waiting for another receipt to be read"), receiptTurn)
			}
		}
		receipt, err := readReceipt(withJobProgress(ctx), deps, budgetID, p)
		if err != nil {
			if wait := waitForServer(ctx, j, err); wait != nil {
				return nil, wait
			}
			if p.Trigger == model.ReceiptAttached && noModel(err) {
				return nil, deps.Reads.Drop(ctx, budgetID, p.TransactionID, j.ID)
			}
			if ctx.Err() == nil {
				if _, saveErr := deps.finish(ctx, budgetID, j.ID, p, nil, receiptProblem(err)); saveErr != nil {
					logger.Logger(ctx).Warn("couldn't save why the receipt wasn't read", "error", saveErr)
				}
			}
			return nil, err
		}
		kept, err := deps.finish(ctx, budgetID, j.ID, p, &receipt, "")
		if err != nil {
			return nil, err
		}
		if p.UploadID != nil {
			if kept {
				if err := saveNext(); err != nil {
					return nil, err
				}
			}
		} else if err := deps.Memory.Remember(ctx, budgetID, p.TransactionID); err != nil {
			// The reading is saved, and the next change to the payment tries again.
			logger.Logger(ctx).Warn("couldn't remember the receipt", "error", err)
		}
		return map[string]any{"items": len(receipt.Items)}, nil
	})
}

// finish saves the reading where it was asked for. It is false when that no
// longer wants it.
func (deps ReceiptDeps) finish(
	ctx context.Context, budgetID, jobID uuid.UUID, p model.ReceiptReadPayload, r *model.Receipt, problem string,
) (bool, error) {
	if p.UploadID != nil {
		return deps.Uploads.Finish(ctx, budgetID, *p.UploadID, jobID, r, problem)
	}
	return true, deps.Reads.Finish(ctx, budgetID, p.TransactionID, jobID, r, problem)
}

func (deps ReceiptDeps) files(ctx context.Context, p model.ReceiptReadPayload) ([][]byte, error) {
	if p.UploadID != nil {
		file, err := deps.UploadFile(ctx, *p.UploadID)
		return [][]byte{file}, err
	}
	files := make([][]byte, len(p.DocumentIDs))
	for i, id := range p.DocumentIDs {
		var err error
		if files[i], err = deps.File(ctx, p.TransactionID, id); err != nil {
			return nil, err
		}
	}
	return files, nil
}

func readReceipt(ctx context.Context, deps ReceiptDeps, budgetID uuid.UUID, p model.ReceiptReadPayload) (model.Receipt, error) {
	// Both models first: no point reading what can't be sorted.
	reader, err := deps.Pipeline.Read(pipeline.WithReceiptModel(ctx, p.Model), budgetID)
	if err != nil {
		return model.Receipt{}, err
	}
	sorter, sortErr := deps.Pipeline.Sort(ctx, budgetID)
	if sortErr != nil && p.Model == nil {
		return model.Receipt{}, sortErr
	}
	files, err := deps.files(ctx, p)
	if err != nil {
		return model.Receipt{}, err
	}
	pages, err := deps.Pages.Pages(ctx, files)
	if err != nil {
		return model.Receipt{}, err
	}
	jobrunner.ReportProgress(ctx, job.Progress{Message: "reading the receipt"})
	receipt, err := reader.ReadReceipt(llmusage.WithPurpose(ctx, model.LLMPurposeReceiptRead), pages)
	if err != nil {
		return model.Receipt{}, err
	}
	if sortErr == nil {
		var sorted model.Receipt
		if sorted, sortErr = sortReceipt(ctx, deps, budgetID, sorter, receipt); sortErr == nil {
			return sorted, nil
		}
	}
	if p.Model == nil || ctx.Err() != nil {
		return model.Receipt{}, sortErr
	}
	// Someone picked a model because the usual one couldn't do it. What it read
	// is kept, and they place the items, rather than sending the receipt again.
	logger.Logger(ctx).Warn("receipt left without categories", "error", sortErr)
	return receipt, nil
}

// sortReceipt gives each item a category, going by what people did before.
func sortReceipt(
	ctx context.Context, deps ReceiptDeps, budgetID uuid.UUID, sorter ports.ReceiptSorter, receipt model.Receipt,
) (model.Receipt, error) {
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
	ctx = llmusage.WithPurpose(ctx, model.LLMPurposeReceiptCategorize)
	known, err := deps.Memory.Known(ctx, budgetID)
	if err != nil {
		logger.Logger(ctx).Warn("couldn't look up the names used before", "error", err)
	}
	if receipt, err = sorter.SortReceipt(ctx, receipt, categories, known); err != nil {
		return receipt, err
	}
	filed, err := deps.Memory.File(ctx, budgetID, receipt, categories,
		func(ctx context.Context, items []model.ReceiptItem, past []ports.PastAnswer) ([]ports.ReceiptPick, error) {
			return sorter.SortLikeBefore(ctx, items, categories, past)
		})
	if err != nil {
		// What was learned is a help, not a need.
		logger.Logger(ctx).Warn("couldn't use what was learned to sort the receipt", "error", err)
	}
	for i := range filed.Items {
		filed.Items[i].SuggestedID = filed.Items[i].CategoryID
	}
	return filed, nil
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
