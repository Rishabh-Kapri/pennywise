package service

import (
	"context"
	"fmt"
	"io"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/storage"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// ReceiptInbox lists a person's bills, opens their files and clears them away.
type ReceiptInbox struct {
	shelf receiptShelf
	store storage.Store
	tx    repository.DBTxn
}

// List returns the caller's bills that aren't cleared, newest first.
func (s ReceiptInbox) List(ctx context.Context) ([]model.ReceiptUploadView, error) {
	user, err := utils.UserIDFromContext(ctx)
	if err != nil {
		return nil, err
	}
	uploads, err := s.shelf.uploads.Open(ctx, utils.MustBudgetID(ctx), user)
	if err != nil {
		return nil, err
	}
	views := make([]model.ReceiptUploadView, len(uploads))
	for i, u := range uploads {
		if views[i], err = s.shelf.view(ctx, u); err != nil {
			return nil, err
		}
	}
	return views, nil
}

// Clear takes a settled bill off the list and discards one that isn't, with
// its file.
func (s ReceiptInbox) Clear(ctx context.Context, id uuid.UUID) error {
	if _, err := s.shelf.own(ctx, id); err != nil {
		return err
	}
	budgetID, file := utils.MustBudgetID(ctx), ""
	err := s.tx.Do(ctx, func(ctx context.Context) error {
		file = ""
		u, err := s.shelf.uploads.Lock(ctx, budgetID, id)
		if err != nil {
			return err
		}
		if u.TransactionID != nil {
			u.Hidden = true
			return s.shelf.uploads.Save(ctx, *u)
		}
		file = u.StoragePath
		return s.shelf.uploads.Delete(ctx, budgetID, id)
	})
	if err == nil && file != "" {
		deleteBillFile(ctx, s.store, file)
	}
	return err
}

// File opens a bill: for its owner, or for cipher while it is being read.
func (s ReceiptInbox) File(ctx context.Context, id uuid.UUID) (*model.ReceiptUpload, io.ReadSeekCloser, error) {
	var u *model.ReceiptUpload
	var err error
	if utils.VerifiedInternalFromContext(ctx) {
		u, err = s.shelf.uploads.Get(ctx, utils.MustBudgetID(ctx), id)
		if err == nil && (u.Receipt != nil || u.TransactionID != nil) {
			err = repository.ErrNotFound
		}
	} else {
		u, err = s.shelf.own(ctx, id)
	}
	if err != nil {
		return nil, nil, err
	}
	f, err := s.store.Open(u.StoragePath)
	if err != nil {
		return nil, nil, fmt.Errorf("open bill: %w", err)
	}
	return u, f, nil
}

func deleteBillFile(ctx context.Context, store storage.Store, path string) {
	if err := store.Delete(path); err != nil {
		logger.Logger(ctx).Warn("couldn't delete a bill's file", "path", path, "error", err)
	}
}
