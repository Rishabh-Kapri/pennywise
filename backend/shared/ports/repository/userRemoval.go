package repository

import (
	"context"

	"github.com/google/uuid"
)

type UserRemovalRepository interface {
	RemoveUser(ctx context.Context, user uuid.UUID, email string, localFiles bool) error
	PendingFiles(ctx context.Context) ([]string, error)
	FileDeleted(ctx context.Context, key string) error
}
