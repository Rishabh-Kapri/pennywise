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

type readableMailboxesKey struct{}

// WithReadableMailboxes sets the mailboxes, in lower case, whose emails the
// caller can read. Missing means none.
func WithReadableMailboxes(ctx context.Context, mailboxes []string) context.Context {
	return context.WithValue(ctx, readableMailboxesKey{}, mailboxes)
}

func ReadableMailboxes(ctx context.Context) []string {
	mailboxes, _ := ctx.Value(readableMailboxesKey{}).([]string)
	return append([]string{}, mailboxes...)
}
