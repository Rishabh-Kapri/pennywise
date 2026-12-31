package memory

import (
	"context"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
)

// readOnly is a store that can be asked, but not taught.
type readOnly struct{ repository.MemoryRepository }

// ReadOnly refuses every change to the store. A method that is added to the
// repository and writes needs a line here.
func ReadOnly(store repository.MemoryRepository) repository.MemoryRepository { return readOnly{store} }

func refused() error { return errs.New(errs.CodeInternalError, "this memory is read only") }

func (readOnly) Lock(context.Context, uuid.UUID) error { return refused() }

func (readOnly) SaveEpisode(context.Context, model.MemoryEpisode, *model.MemoryVector) (*model.MemoryEpisode, error) {
	return nil, refused()
}

func (readOnly) DeleteEpisode(context.Context, uuid.UUID, uuid.UUID) error { return refused() }

func (readOnly) AddFeedback(context.Context, model.MemoryFeedback, *model.MemoryVector) (*model.MemoryFeedback, error) {
	return nil, refused()
}

func (readOnly) RetireFeedback(context.Context, uuid.UUID, []uuid.UUID) error { return refused() }

func (readOnly) SetApplies(context.Context, uuid.UUID, uuid.UUID, model.MemoryApplies) error {
	return refused()
}

func (readOnly) SetNotes(context.Context, uuid.UUID, model.MemorySubject, []model.MemoryNote) error {
	return refused()
}

func (readOnly) SetVector(context.Context, uuid.UUID, model.MemoryText, model.MemoryVector) error {
	return refused()
}
