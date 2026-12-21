package utils

import (
	"context"
	"github.com/google/uuid"
)

type originalReadersKey struct{}

// WithOriginalReaders sets the uploaders whose originals the caller can read.
// An empty slice denies access. Only internal statement workers omit the scope.
func WithOriginalReaders(ctx context.Context, ids []uuid.UUID) context.Context {
	return context.WithValue(ctx, originalReadersKey{}, append([]uuid.UUID{}, ids...))
}
func OriginalReaders(ctx context.Context) []uuid.UUID {
	ids, _ := ctx.Value(originalReadersKey{}).([]uuid.UUID)
	return ids
}
