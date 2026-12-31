package repository

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
)

// MemoryRepository stores the agent's long-term memory. Only cipher's memory
// service writes through it: that is where the rules are. A nil vector is saved
// as missing, to be filled in later.
type MemoryRepository interface {
	// Lock makes changes to one budget's memory wait for each other until the
	// transaction in ctx ends.
	Lock(ctx context.Context, budgetID uuid.UUID) error

	// SaveEpisode adds the episode, or updates the one with its key. Facts are
	// only ever added. An episode keeps the person it was first saved for.
	SaveEpisode(ctx context.Context, e model.MemoryEpisode, v *model.MemoryVector) (*model.MemoryEpisode, error)
	// EpisodesOf lists the episodes a fact belongs to.
	EpisodesOf(ctx context.Context, budgetID uuid.UUID, fact model.MemoryFact) ([]uuid.UUID, error)
	// DeleteEpisode removes it with its feedback.
	DeleteEpisode(ctx context.Context, budgetID, id uuid.UUID) error

	// AddFeedback returns ErrNotFound when a category or the episode isn't in
	// the budget.
	AddFeedback(ctx context.Context, f model.MemoryFeedback, v *model.MemoryVector) (*model.MemoryFeedback, error)
	// EpisodeFeedback and FeedbackAbout leave out retired feedback, and give the
	// newest first.
	EpisodeFeedback(ctx context.Context, budgetID, episodeID uuid.UUID) ([]model.MemoryFeedback, error)
	FeedbackAbout(ctx context.Context, budgetID uuid.UUID, s model.MemorySubject) ([]model.MemoryFeedback, error)
	RetireFeedback(ctx context.Context, budgetID uuid.UUID, ids []uuid.UUID) error

	// Payments lists the confirmed payments among ids, or all of them when ids is
	// nil, by date. unseen leaves out those memory ever held an answer about.
	Payments(ctx context.Context, budgetID uuid.UUID, ids []uuid.UUID, unseen bool) ([]model.MemoryPayment, error)
	// PaymentFeedback is the live answer about each payment that has one.
	PaymentFeedback(ctx context.Context, budgetID uuid.UUID, transactionIDs []uuid.UUID) ([]model.MemoryFeedback, error)
	SetApplies(ctx context.Context, budgetID, feedbackID uuid.UUID, applies model.MemoryApplies) error
	// Knew reports whether memory ever held an answer about the subject, even a
	// forgotten one.
	Knew(ctx context.Context, budgetID uuid.UUID, s model.MemorySubject) (bool, error)
	Place(ctx context.Context, budgetID, payeeID, categoryID uuid.UUID) (model.MemoryPlace, error)
	// Past lists the live answers about a merchant, newest first.
	Past(ctx context.Context, budgetID uuid.UUID, key string, limit int) ([]model.MemoryPast, error)
	// Things lists what people filed before, in their own words, newest first.
	Things(ctx context.Context, budgetID uuid.UUID, limit int) ([]string, error)

	// SetNotes makes notes the only open ones about the subject. Each needs at
	// least one feedback For it, whose vector it takes.
	SetNotes(ctx context.Context, budgetID uuid.UUID, s model.MemorySubject, notes []model.MemoryNote) error
	// Notes lists the open notes the user may see. Note gets one of them.
	Notes(ctx context.Context, budgetID, userID uuid.UUID) ([]model.MemoryNote, error)
	Note(ctx context.Context, budgetID, userID, id uuid.UUID) (*model.MemoryNote, error)

	Search(ctx context.Context, q model.MemorySearch) (model.MemoryRecall, error)
	// Alike ranks the same answers, word meanings and episodes as Search, with
	// their scores, to show how it chose. Without a UserID it has no episodes.
	Alike(ctx context.Context, q model.MemorySearch) ([]model.MemoryAlike, error)
	// Episodes searches one person's episodes, within a period if it has one.
	Episodes(ctx context.Context, q model.MemoryEpisodeSearch) ([]model.MemoryEpisode, error)

	// Unembedded lists rows without a vector from embeddingModel. SetVector
	// fills one in, unless its text has changed since.
	Unembedded(ctx context.Context, budgetID uuid.UUID, embeddingModel string, limit int) ([]model.MemoryText, error)
	SetVector(ctx context.Context, budgetID uuid.UUID, t model.MemoryText, v model.MemoryVector) error
}
