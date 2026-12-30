package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"slices"
	"time"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/receipt"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// receiptWait is how long a reading may take before it counts as lost, so a
// worker that stopped can't leave a receipt being read for good.
const receiptWait = 10 * time.Minute

// receiptFiles opens attached documents.
type receiptFiles interface {
	Content(ctx context.Context, id uuid.UUID) (*model.TransactionDocument, io.ReadSeekCloser, error)
}

// Receipts reads the receipts attached to a payment and suggests a split. It
// never changes the payment: the user saves the split like any other.
type Receipts struct {
	Documents    repository.TransactionDocumentRepository
	Files        receiptFiles
	Access       *DocumentAccessPolicy
	Transactions repository.TransactionRepository
	Reads        repository.ReceiptReadRepository
	Categories   repository.CategoryRepository
	Broker       job.Broker
	DBTxn        repository.DBTxn
	Memory       ReceiptMemory
}

// Read starts reading every document on the transaction the user can open,
// together: they may be pages of one receipt.
func (s Receipts) Read(ctx context.Context, transactionID uuid.UUID) (model.ReceiptView, error) {
	documents, err := s.pages(ctx, transactionID)
	if err != nil {
		return model.ReceiptView{}, err
	}
	if view, err := s.View(ctx, transactionID); err != nil || view.Status == model.ReceiptReading {
		return view, err
	}
	if err := s.queue(ctx, transactionID, documents, ""); err != nil {
		return model.ReceiptView{}, err
	}
	return model.ReceiptView{Status: model.ReceiptReading}, nil
}

// start reads the transaction's receipts for no one in particular, in place of
// any reading there is.
func (s Receipts) start(ctx context.Context, transactionID uuid.UUID, trigger model.ReceiptTrigger) error {
	documents, err := s.pages(ctx, transactionID)
	if err != nil {
		return err
	}
	return s.queue(ctx, transactionID, documents, trigger)
}

// pages lists the documents of the transaction that make up its receipt.
func (s Receipts) pages(ctx context.Context, transactionID uuid.UUID) ([]uuid.UUID, error) {
	budgetID := utils.MustBudgetID(ctx)
	if s.Broker == nil {
		return nil, errs.New(errs.CodeJobEnqueueFailed, "reading receipts needs the job queue (JOB_DRIVER)")
	}
	txn, err := s.Transactions.GetById(ctx, budgetID, transactionID)
	if err != nil {
		return nil, errs.Wrap(errs.CodeTransactionLookupFailed, "transaction not found", err)
	}
	if txn.Amount >= 0 || txn.TransferAccountID != nil {
		return nil, errs.New(errs.CodeInvalidArgument, "Only a payment can be split from a receipt.")
	}
	documents, err := s.Documents.GetByTransactionId(ctx, budgetID, transactionID)
	if err != nil {
		return nil, err
	}
	// A bill's PDF may only be read by a model the owner allowed for bills.
	documents = slices.DeleteFunc(documents, func(d model.TransactionDocument) bool { return d.FromBill })
	if len(documents) == 0 {
		return nil, errs.New(errs.CodeInvalidArgument, "Attach a receipt first.")
	}
	if len(documents) > receipt.MaxPages {
		return nil, errs.New(errs.CodeInvalidArgument, "At most %d receipt pages can be read.", receipt.MaxPages)
	}
	var total int64
	ids := make([]uuid.UUID, 0, len(documents))
	for _, d := range documents {
		total += d.SizeBytes
		if total > receipt.MaxBytes {
			return nil, errs.New(errs.CodeInvalidArgument, "A receipt can be up to %d MB.", receipt.MaxBytes>>20)
		}
		ids = append(ids, d.ID)
	}
	return ids, nil
}

func (s Receipts) queue(ctx context.Context, transactionID uuid.UUID, documents []uuid.UUID, trigger model.ReceiptTrigger) error {
	budgetID := utils.MustBudgetID(ctx)
	user, err := utils.UserIDFromContext(ctx)
	if err != nil {
		return err
	}
	body, err := json.Marshal(model.ReceiptReadPayload{TransactionID: transactionID, DocumentIDs: documents, Trigger: trigger})
	if err != nil {
		return err
	}
	options := []job.EnqueueOption{job.WithQueue(model.QueueCipher), job.WithBudgetID(&budgetID)}
	if trigger == model.ReceiptAttached {
		options = append(options, job.WithRunAt(time.Now().Add(attachedWait)))
	}
	// Together, so the job can't finish before there is a reading to fill.
	return s.DBTxn.Do(ctx, func(ctx context.Context) error {
		queued, err := s.Broker.Enqueue(ctx, model.JobTypeReceiptRead, body, options...)
		if err != nil {
			return errs.Wrap(errs.CodeJobEnqueueFailed, "error queueing "+model.JobTypeReceiptRead, err)
		}
		return s.Reads.Start(ctx, budgetID, model.ReceiptRead{
			TransactionID: transactionID, DocumentIDs: documents, RequestedBy: user,
		}, queued.JobID)
	})
}

// View returns the transaction's reading as a split of what the payment is
// now. Someone who can't open every document it was read from is told of none.
func (s Receipts) View(ctx context.Context, transactionID uuid.UUID) (model.ReceiptView, error) {
	budgetID, none := utils.MustBudgetID(ctx), model.ReceiptView{Status: model.ReceiptNotRead}
	read, err := s.Reads.Get(ctx, budgetID, transactionID)
	if err != nil || read == nil {
		return none, err
	}
	documents, err := s.Documents.GetByTransactionId(ctx, budgetID, transactionID)
	if err != nil {
		return none, err
	}
	open := map[uuid.UUID]bool{}
	for _, d := range documents {
		open[d.ID] = true
	}
	for _, id := range read.DocumentIDs {
		if !open[id] {
			return none, nil
		}
	}
	status, problem := readingStatus(*read)
	if status == model.ReceiptReady {
		txn, err := s.Transactions.GetById(ctx, budgetID, transactionID)
		if err != nil {
			return none, errs.Wrap(errs.CodeTransactionLookupFailed, "transaction not found", err)
		}
		for i := range read.Receipt.Items {
			read.Receipt.Items[i].Line = i + 1
		}
		suggestion := receipt.Suggest(*read.Receipt, math.Abs(txn.Amount))
		return model.ReceiptView{Status: model.ReceiptReady, Suggestion: &suggestion}, nil
	}
	return model.ReceiptView{Status: status, Error: problem}, nil
}

// readingStatus is how far a reading got, and why it failed in words.
func readingStatus(read model.ReceiptRead) (model.ReceiptStatus, string) {
	switch {
	case read.Receipt != nil:
		return model.ReceiptReady, ""
	case read.Error != "":
		return model.ReceiptFailed, read.Error
	// One that waits its turn, or for the owner's server, isn't lost.
	case !read.Pending() && time.Since(read.RequestedAt) > receiptWait:
		return model.ReceiptFailed, "Reading the receipt took too long. Try again."
	}
	return model.ReceiptReading, ""
}

// Place files one item of the reading where a person says, and returns the split
// that makes. The payment itself changes only when they use the split.
func (s Receipts) Place(ctx context.Context, transactionID uuid.UUID, line int, name string, categoryID uuid.UUID) (model.ReceiptView, error) {
	budgetID := utils.MustBudgetID(ctx)
	user, err := utils.UserIDFromContext(ctx)
	if err != nil {
		return model.ReceiptView{}, err
	}
	changed := errs.New(errs.CodeInvalidArgument, "The receipt was read again. Look at it once more.")
	// View answers only for someone who can open what it was read from.
	if view, err := s.View(ctx, transactionID); err != nil || view.Status != model.ReceiptReady {
		if err == nil {
			err = changed
		}
		return view, err
	}
	all, err := s.Categories.GetAllSimplified(ctx, budgetID)
	if err != nil {
		return model.ReceiptView{}, err
	}
	if !slices.ContainsFunc(all, func(c model.CategorySimplified) bool { return c.ID == categoryID && !model.IsUncategorized(c.Name) }) {
		return model.ReceiptView{}, errs.New(errs.CodeInvalidArgument, "Choose one of your categories.")
	}
	err = s.Reads.Place(ctx, budgetID, transactionID, line, name, categoryID, user)
	if errors.Is(err, repository.ErrNotFound) {
		return model.ReceiptView{}, changed
	}
	if err != nil {
		return model.ReceiptView{}, err
	}
	s.Memory.Changed(ctx, transactionID)
	return s.View(ctx, transactionID)
}

// File opens one document of a reading that is under way, for the service
// doing it. Services can't open users' files otherwise: this gives only what
// the person who asked can still open, and only until the reading is done.
func (s Receipts) File(ctx context.Context, transactionID, documentID uuid.UUID) (*model.TransactionDocument, io.ReadSeekCloser, error) {
	missing := errs.New(errs.CodeTransactionLookupFailed, "no such document to read")
	if !utils.VerifiedInternalFromContext(ctx) {
		return nil, nil, missing
	}
	read, err := s.Reads.Get(ctx, utils.MustBudgetID(ctx), transactionID)
	if err != nil {
		return nil, nil, err
	}
	if read == nil || read.Receipt != nil || !slices.Contains(read.DocumentIDs, documentID) {
		return nil, nil, missing
	}
	if ctx, err = s.Access.As(ctx, read.RequestedBy); err != nil {
		return nil, nil, err
	}
	return s.Files.Content(ctx, documentID)
}
