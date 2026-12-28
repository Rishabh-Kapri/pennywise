package service

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/storage"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

type UserRemoval struct {
	Auth interface {
		GetCurrentUser(context.Context, uuid.UUID) (*model.CurrentAuthUserResponse, error)
	}
	Repo       repository.UserRemovalRepository
	LocalFiles storage.Store
}

var ErrCannotRemoveUser = errors.New("confirm the email of a non-demo account")

func (s UserRemoval) Remove(ctx context.Context, id uuid.UUID, email string) error {
	user, err := s.Auth.GetCurrentUser(ctx, id)
	if err != nil {
		return err
	}
	for _, provider := range user.Providers {
		if provider.ProviderID == demoGoogleID {
			return ErrCannotRemoveUser
		}
	}
	email = strings.TrimSpace(email)
	if email == "" || !strings.EqualFold(email, user.Email) {
		return ErrCannotRemoveUser
	}
	if err := s.Repo.RemoveUser(ctx, id, email, s.LocalFiles != nil); err != nil {
		return err
	}
	s.CleanFiles(ctx)
	return nil
}

// Delete local files only after commit. Unfinished work is retried by the scheduler.
func (s UserRemoval) CleanFiles(ctx context.Context) {
	if s.LocalFiles == nil {
		return
	}
	paths, err := s.Repo.PendingFiles(ctx)
	if err != nil {
		logger.Logger(ctx).Error("could not load pending file deletions")
		return
	}
	for _, p := range paths {
		if ctx.Err() != nil {
			return
		}
		if s.LocalFiles.Delete(p) != nil || s.Repo.FileDeleted(ctx, p) != nil {
			logger.Logger(ctx).Error("could not complete pending file deletion")
		}
	}
}
