package service

import (
	"context"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// receiptDocuments keeps a bill's file with the transaction it belongs to.
type receiptDocuments interface {
	Attach(ctx context.Context, transactionId uuid.UUID, storagePath, mimeType string, size int64) (*model.TransactionDocument, error)
	Detach(ctx context.Context, id uuid.UUID) error
}

// receiptSettler gives a bill its transaction, whoever decided which: cipher's
// reading or a person.
type receiptSettler struct {
	shelf     receiptShelf
	memory    ReceiptMemory
	reads     repository.ReceiptReadRepository
	payments  repository.TransactionRepository
	documents receiptDocuments
	websocket WebsocketService
	tx        repository.DBTxn
}

// settle runs decide on a locked bill, saves it, and attaches the bill to the
// transaction decide returns. Clients hear of the transaction afterwards.
func (s receiptSettler) settle(
	ctx context.Context, id uuid.UUID, decide func(context.Context, *model.ReceiptUpload) (*uuid.UUID, error),
) error {
	budgetID := utils.MustBudgetID(ctx)
	var settled *uuid.UUID
	err := s.tx.Do(ctx, func(ctx context.Context) error {
		settled = nil // the transaction may run again
		u, err := s.shelf.uploads.Lock(ctx, budgetID, id)
		if err != nil {
			return err
		}
		txn, err := decide(ctx, u)
		if err != nil {
			return err
		}
		if txn != nil {
			if err := s.attach(ctx, u, *txn); err != nil {
				return err
			}
			settled = txn
		}
		return s.shelf.uploads.Save(ctx, *u)
	})
	if err != nil || settled == nil {
		return err
	}
	s.memory.Changed(ctx, *settled)
	// Not the phone notification: it tags the transaction with where the phone
	// is now, which for a bill is seldom the shop.
	if txn, err := s.payments.GetById(ctx, budgetID, *settled); err == nil && s.websocket != nil {
		if err := s.websocket.SendNotification(ctx, budgetID, model.EventTransactionCreated, []model.Transaction{*txn}); err != nil {
			logger.Logger(ctx).Warn("couldn't announce a bill's transaction", "transactionId", *settled, "error", err)
		}
	}
	return nil
}

// attach makes the bill's file a document of the transaction, along with what
// was read off it, so its split can be suggested without reading it again.
func (s receiptSettler) attach(ctx context.Context, u *model.ReceiptUpload, txn uuid.UUID) error {
	doc, err := s.documents.Attach(ctx, txn, u.StoragePath, u.MimeType, u.SizeBytes)
	if err != nil {
		return err
	}
	u.TransactionID, u.DocumentID, u.Problem = &txn, &doc.ID, ""
	if u.Receipt == nil {
		return nil
	}
	reading := uuid.New()
	if err := s.reads.Start(ctx, u.BudgetID, model.ReceiptRead{
		TransactionID: txn, DocumentIDs: []uuid.UUID{doc.ID}, RequestedBy: u.UploadedBy,
	}, reading); err != nil {
		return err
	}
	return s.reads.Finish(ctx, u.BudgetID, txn, reading, u.Receipt, "")
}
