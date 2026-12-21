package repository

import (
	"context"
	"github.com/google/uuid"
)

type DocumentSharing interface {
	MailOwners(context.Context, uuid.UUID) (map[string]uuid.UUID, error)
	// Shared returns enabled grants, keyed by importer and mailbox.
	Shared(context.Context, uuid.UUID) (uuid.UUID, map[uuid.UUID]map[string]bool, error)
	SetShared(context.Context, uuid.UUID, uuid.UUID, string, bool) error
}
