package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/storage"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// ReceiptIntake takes bills added on their own and has cipher read them.
type ReceiptIntake struct {
	shelf    receiptShelf
	accounts repository.AccountRepository
	store    storage.Store
	broker   job.Broker
	tx       repository.DBTxn
}

// Add stores a bill, one file or the photos of its pages in order, and starts
// reading it.
func (s ReceiptIntake) Add(ctx context.Context, accountID uuid.UUID, files []ScanPage) (model.ReceiptUploadView, error) {
	var none model.ReceiptUploadView
	if s.broker == nil {
		return none, errs.New(errs.CodeJobEnqueueFailed, "reading bills needs the job queue (JOB_DRIVER)")
	}
	budgetID := utils.MustBudgetID(ctx)
	user, err := utils.UserIDFromContext(ctx)
	if err != nil {
		return none, err
	}
	if err := checkPaidFrom(ctx, s.accounts, budgetID, accountID); err != nil {
		return none, err
	}
	data, mimeType, ext, err := receiptFile(files)
	if err != nil {
		return none, err
	}
	hash := sha256.New()
	for _, f := range files {
		hash.Write(f.Data)
	}
	upload := model.ReceiptUpload{
		ID: uuid.New(), BudgetID: budgetID, AccountID: accountID, UploadedBy: user,
		MimeType: mimeType, SizeBytes: int64(len(data)), ContentHash: hex.EncodeToString(hash.Sum(nil)),
	}
	same, err := s.shelf.uploads.SameFile(ctx, budgetID, upload.ContentHash)
	if err != nil {
		return none, err
	}
	if same != nil {
		return none, errs.New(errs.CodeInvalidArgument, "This bill was already added on %s.", same.CreatedAt.Format("2 Jan 2006"))
	}
	upload.StoragePath, err = s.store.Save(budgetID.String()+"/bills", upload.ID.String()+ext, bytes.NewReader(data))
	if err != nil {
		return none, errs.Wrap(errs.CodeInternalError, "error storing bill", err)
	}
	// Together, so the job can't finish before there is a row to fill.
	err = s.tx.Do(ctx, func(ctx context.Context) error {
		jobID, err := s.enqueue(ctx, budgetID, upload.ID)
		if err != nil {
			return err
		}
		upload.JobID = &jobID
		created, err := s.shelf.uploads.Create(ctx, upload)
		if err == nil {
			upload = *created
		}
		return err
	})
	if err != nil {
		deleteBillFile(ctx, s.store, upload.StoragePath)
		return none, err
	}
	return s.shelf.view(ctx, upload)
}

func (s ReceiptIntake) enqueue(ctx context.Context, budgetID, id uuid.UUID) (uuid.UUID, error) {
	body, err := json.Marshal(model.ReceiptReadPayload{UploadID: &id})
	if err != nil {
		return uuid.Nil, err
	}
	queued, err := s.broker.Enqueue(ctx, model.JobTypeReceiptRead, body, job.WithQueue(model.QueueCipher), job.WithBudgetID(&budgetID))
	if err != nil {
		return uuid.Nil, errs.Wrap(errs.CodeJobEnqueueFailed, "error queueing "+model.JobTypeReceiptRead, err)
	}
	return queued.JobID, nil
}

// Again reads a waiting bill once more.
func (s ReceiptIntake) Again(ctx context.Context, id uuid.UUID) (model.ReceiptUploadView, error) {
	if _, err := s.shelf.own(ctx, id); err != nil {
		return model.ReceiptUploadView{}, err
	}
	if s.broker == nil {
		return model.ReceiptUploadView{}, errs.New(errs.CodeJobEnqueueFailed, "reading bills needs the job queue (JOB_DRIVER)")
	}
	budgetID := utils.MustBudgetID(ctx)
	err := s.tx.Do(ctx, func(ctx context.Context) error {
		u, err := s.shelf.uploads.Lock(ctx, budgetID, id)
		if err != nil {
			return err
		}
		if u.TransactionID != nil {
			return errReceiptSettled
		}
		if u.Problem == "" && time.Since(u.RequestedAt) <= receiptWait {
			return nil // it is being read
		}
		jobID, err := s.enqueue(ctx, budgetID, id)
		if err != nil {
			return err
		}
		return s.shelf.uploads.Start(ctx, budgetID, id, jobID)
	})
	if err != nil {
		return model.ReceiptUploadView{}, err
	}
	return s.shelf.viewOwn(ctx, id)
}

// checkPaidFrom refuses accounts whose money isn't budgeted: what a bill lists
// couldn't be given categories there.
func checkPaidFrom(ctx context.Context, accounts repository.AccountRepository, budgetID, id uuid.UUID) error {
	account, err := accounts.GetById(ctx, budgetID, id)
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		return err
	}
	if account == nil || err != nil || account.Deleted || account.Closed || !isBudgetAccount(account.Type) {
		return errs.New(errs.CodeInvalidArgument, "Choose the account you paid from.")
	}
	return nil
}
