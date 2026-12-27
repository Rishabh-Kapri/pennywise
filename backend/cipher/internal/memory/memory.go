// Package memory is the agent's long-term memory (docs/memory.md): what
// happened, what people answered, and what was learned from the answers.
// Everything that remembers goes through Service, which holds the rules:
//
//   - Notes come only from feedback, and are worked out again whenever the
//     feedback about their subject changes. No model writes one.
//   - What someone chose or said beats what they only accepted, and their
//     latest beats their earlier.
//   - When two people disagree, both notes stay and are marked disputed.
//   - A merchant answers for many payments, so one odd answer doesn't change it:
//     see merchants.go.
//
// Memory shapes suggestions. It never changes a transaction.
package memory

import (
	"context"
	"slices"
	"strings"
	"unicode/utf8"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
)

const (
	maxText      = 500 // characters
	defaultLimit = 8
	// knownThings keeps a sorting prompt short enough for a small model.
	knownThings = 150
)

// Embedder turns text into a vector with the budget's embedding model. It
// returns nil when the budget has none.
type Embedder interface {
	Embed(ctx context.Context, budgetID uuid.UUID, text string) (*model.MemoryVector, error)
}

type Service struct {
	Store    repository.MemoryRepository
	Txn      repository.DBTxn
	Embedder Embedder
}

// Answer is where a person put one thing.
type Answer struct {
	By        uuid.UUID
	Thing     string // in plain words, without a brand: "laundry basket"
	Suggested *uuid.UUID
	Chosen    uuid.UUID
}

func (a Answer) verdict() model.MemoryVerdict {
	switch {
	case a.Suggested == nil:
		return model.MemoryStated
	case *a.Suggested == a.Chosen:
		return model.MemoryAccepted
	}
	return model.MemoryCorrected
}

// Statement is something a person told the agent to remember. CategoryID is set
// for model.MemoryCategory, where Text is the thing that belongs there.
type Statement struct {
	Kind       model.MemoryKind
	Text       string
	CategoryID *uuid.UUID
}

// SaveEpisode remembers an event, or updates the one with the same key. Don't
// call it in a transaction: it may wait for a model.
func (s Service) SaveEpisode(ctx context.Context, e model.MemoryEpisode) (*model.MemoryEpisode, error) {
	e.Summary = oneLine(e.Summary)
	if e.Summary == "" || e.Key == "" || e.HappenedOn.IsZero() {
		return nil, errs.New(errs.CodeInvalidArgument, "an episode needs a key, a summary and a date")
	}
	return s.Store.SaveEpisode(ctx, e, s.vectors(ctx, e.BudgetID, e.Text())[e.Text()])
}

// RecordAnswers keeps what people did with the suggestions for an episode. It
// replaces the episode's earlier answers, so one event never counts twice. An
// answer that hasn't changed stays as it was: a correction doesn't become an
// accept because the agent has since learned to suggest it.
func (s Service) RecordAnswers(ctx context.Context, budgetID, episodeID uuid.UUID, answers []Answer) error {
	things := make([]string, len(answers))
	for i, a := range answers {
		var err error
		if things[i], err = clean(a.Thing); err != nil {
			return err
		}
	}
	vectors := s.vectors(ctx, budgetID, things...)
	return s.change(ctx, budgetID, func(ctx context.Context) error {
		earlier, err := s.Store.EpisodeFeedback(ctx, budgetID, episodeID)
		if err != nil {
			return err
		}
		var add []model.MemoryFeedback
		var retire []uuid.UUID
		var changed []model.MemorySubject
		same := func(f, g model.MemoryFeedback) bool {
			return f.UserID == g.UserID && f.SubjectKey == g.SubjectKey && *f.CategoryID == *g.CategoryID
		}
		wanted := make([]model.MemoryFeedback, len(answers))
		for i, a := range answers {
			wanted[i] = model.MemoryFeedback{
				BudgetID: budgetID, UserID: a.By, EpisodeID: &episodeID, Kind: model.MemoryCategory, Verdict: a.verdict(),
				Subject: things[i], SubjectKey: subjectKey(things[i]), SuggestedCategoryID: a.Suggested, CategoryID: &a.Chosen,
			}
			known := func(f model.MemoryFeedback) bool { return same(f, wanted[i]) }
			if !slices.ContainsFunc(earlier, known) && !slices.ContainsFunc(add, known) {
				add = append(add, wanted[i])
				changed = append(changed, wanted[i].About())
			}
		}
		for _, f := range earlier {
			if !slices.ContainsFunc(wanted, func(w model.MemoryFeedback) bool { return same(f, w) }) {
				retire = append(retire, f.ID)
				changed = append(changed, f.About())
			}
		}
		if err := s.Store.RetireFeedback(ctx, budgetID, retire); err != nil {
			return err
		}
		for _, f := range add {
			if _, err := s.Store.AddFeedback(ctx, f, vectors[f.Subject]); err != nil {
				return err
			}
		}
		return s.learn(ctx, budgetID, changed...)
	})
}

// Tell remembers something a person said outright. Only their own words may
// come here, never text from an email or a tool result.
func (s Service) Tell(ctx context.Context, budgetID, userID uuid.UUID, said Statement) error {
	text, err := clean(said.Text)
	if err != nil {
		return err
	}
	switch said.Kind {
	case model.MemoryCategory, model.MemoryMeaning, model.MemoryPreference:
	default:
		return errs.New(errs.CodeInvalidArgument, "unknown kind of memory %q", said.Kind)
	}
	if (said.Kind == model.MemoryCategory) != (said.CategoryID != nil) {
		return errs.New(errs.CodeInvalidArgument, "a category goes with a thing that belongs in it, and nothing else")
	}
	f := model.MemoryFeedback{
		BudgetID: budgetID, UserID: userID, Kind: said.Kind, Verdict: model.MemoryStated,
		Subject: text, SubjectKey: subjectKey(text), CategoryID: said.CategoryID,
	}
	vector := s.vectors(ctx, budgetID, text)[text]
	return s.change(ctx, budgetID, func(ctx context.Context) error {
		if _, err := s.Store.AddFeedback(ctx, f, vector); err != nil {
			return err
		}
		return s.learn(ctx, budgetID, f.About())
	})
}

// Notes lists what was learned that the person may see.
func (s Service) Notes(ctx context.Context, budgetID, userID uuid.UUID) ([]model.MemoryNote, error) {
	return s.Store.Notes(ctx, budgetID, userID)
}

// Things are what people filed before, in plain words, the latest first.
func (s Service) Things(ctx context.Context, budgetID uuid.UUID) ([]string, error) {
	return s.Store.Things(ctx, budgetID, knownThings)
}

// Forget drops a note with every answer about its subject, whoever gave it, so
// nothing brings it back.
func (s Service) Forget(ctx context.Context, budgetID, userID, noteID uuid.UUID) error {
	return s.change(ctx, budgetID, func(ctx context.Context) error {
		note, err := s.Store.Note(ctx, budgetID, userID, noteID)
		if err != nil {
			return err
		}
		behind, err := s.Store.FeedbackAbout(ctx, budgetID, note.About())
		if err != nil {
			return err
		}
		ids := make([]uuid.UUID, len(behind))
		for i, f := range behind {
			ids[i] = f.ID
		}
		if err := s.Store.RetireFeedback(ctx, budgetID, ids); err != nil {
			return err
		}
		return s.learn(ctx, budgetID, note.About())
	})
}

// RemoveFact forgets the episodes built on a fact that was deleted, and works
// out again what was learned from them.
func (s Service) RemoveFact(ctx context.Context, budgetID uuid.UUID, fact model.MemoryFact) error {
	return s.change(ctx, budgetID, func(ctx context.Context) error {
		episodes, err := s.Store.EpisodesOf(ctx, budgetID, fact)
		if err != nil {
			return err
		}
		var changed []model.MemorySubject
		for _, id := range episodes {
			feedback, err := s.Store.EpisodeFeedback(ctx, budgetID, id)
			if err != nil {
				return err
			}
			for _, f := range feedback {
				changed = append(changed, f.About())
			}
			if err := s.Store.DeleteEpisode(ctx, budgetID, id); err != nil {
				return err
			}
		}
		return s.learn(ctx, budgetID, changed...)
	})
}

// Recall finds what is known that is like text. There is no cut-off on
// likeness: "treadmill" and "yoga mat" aren't close as words, though an answer
// about one matters for the other. Whoever asks decides what applies.
func (s Service) Recall(ctx context.Context, budgetID, userID uuid.UUID, text string, limit int) (model.MemoryRecall, error) {
	if limit <= 0 {
		limit = defaultLimit
	}
	text = oneLine(text)
	return s.Store.Search(ctx, model.MemorySearch{
		BudgetID: budgetID, UserID: userID, Text: text, Limit: limit, Vector: s.vectors(ctx, budgetID, text)[text],
	})
}

// Episodes finds what happened to one person, by what it was, when, or both.
func (s Service) Episodes(ctx context.Context, q model.MemoryEpisodeSearch) ([]model.MemoryEpisode, error) {
	if q.Limit <= 0 {
		q.Limit = defaultLimit
	}
	q.Text = oneLine(q.Text)
	q.Vector = s.vectors(ctx, q.BudgetID, q.Text)[q.Text]
	return s.Store.Episodes(ctx, q)
}

// FillVectors embeds up to limit rows that were saved while the embedding model
// was away, or by another model. It returns how many it did.
func (s Service) FillVectors(ctx context.Context, budgetID uuid.UUID, limit int) (int, error) {
	// Which model is in use only shows in an answer from it.
	probe, err := s.Embedder.Embed(ctx, budgetID, "memory")
	if err != nil || probe == nil {
		return 0, err
	}
	texts, err := s.Store.Unembedded(ctx, budgetID, probe.Model, limit)
	if err != nil {
		return 0, err
	}
	for i, t := range texts {
		v, err := s.Embedder.Embed(ctx, budgetID, t.Text)
		if err != nil || v == nil {
			return i, err
		}
		if err := s.Store.SetVector(ctx, budgetID, t, *v); err != nil {
			return i, err
		}
	}
	return len(texts), nil
}

// change runs one change to a budget's memory at a time, so two answers about
// the same thing can't each miss the other.
func (s Service) change(ctx context.Context, budgetID uuid.UUID, fn func(context.Context) error) error {
	return s.Txn.Do(ctx, func(ctx context.Context) error {
		if err := s.Store.Lock(ctx, budgetID); err != nil {
			return err
		}
		return fn(ctx)
	})
}

// learn works out the notes about each subject from the feedback that counts.
func (s Service) learn(ctx context.Context, budgetID uuid.UUID, subjects ...model.MemorySubject) error {
	type done struct {
		kind  model.MemoryKind
		key   string
		owner uuid.UUID
	}
	seen := map[done]bool{}
	for _, about := range subjects {
		d := done{kind: about.Kind, key: about.Key}
		if about.Owner != nil {
			d.owner = *about.Owner
		}
		if seen[d] {
			continue
		}
		seen[d] = true
		feedback, err := s.Store.FeedbackAbout(ctx, budgetID, about)
		if err != nil {
			return err
		}
		if err := s.Store.SetNotes(ctx, budgetID, about, concludeAbout(about.Kind, feedback)); err != nil {
			return err
		}
	}
	return nil
}

func concludeAbout(kind model.MemoryKind, feedback []model.MemoryFeedback) []model.MemoryNote {
	if kind == model.MemoryMerchant {
		return concludeMerchant(feedback)
	}
	return conclude(feedback)
}

// conclude turns the feedback about one subject, newest first, into notes: one
// for each category somebody now holds it belongs in.
func conclude(feedback []model.MemoryFeedback) []model.MemoryNote {
	holds := map[uuid.UUID]model.MemoryFeedback{} // by person
	var people []uuid.UUID
	for _, f := range feedback {
		held, ok := holds[f.UserID]
		if !ok {
			people = append(people, f.UserID)
		}
		if !ok || held.Verdict == model.MemoryAccepted && f.Verdict != model.MemoryAccepted {
			holds[f.UserID] = f
		}
	}
	var notes []model.MemoryNote
	for _, person := range people {
		held := holds[person]
		if slices.ContainsFunc(notes, func(n model.MemoryNote) bool { return category(n.CategoryID) == category(held.CategoryID) }) {
			continue
		}
		n := model.MemoryNote{CategoryID: held.CategoryID}
		for _, f := range feedback {
			if category(f.CategoryID) != category(held.CategoryID) {
				n.Against = append(n.Against, f.ID)
				continue
			}
			if n.Body == "" {
				n.Body = f.Subject
			}
			n.For = append(n.For, f.ID)
		}
		notes = append(notes, n)
	}
	return notes
}

func category(id *uuid.UUID) uuid.UUID {
	if id == nil {
		return uuid.Nil
	}
	return *id
}

// vectors embeds each text. Remembering matters more than searching well, so a
// model that is away leaves texts out, for FillVectors to catch up on.
func (s Service) vectors(ctx context.Context, budgetID uuid.UUID, texts ...string) map[string]*model.MemoryVector {
	out := map[string]*model.MemoryVector{}
	for _, text := range texts {
		if _, done := out[text]; done || text == "" {
			continue
		}
		v, err := s.Embedder.Embed(ctx, budgetID, text)
		if err != nil {
			// The next one would wait just as long.
			logger.Logger(ctx).Warn("memory: no embedding, going by words for now", "error", err)
			return out
		}
		out[text] = v
	}
	return out
}

func clean(text string) (string, error) {
	text = oneLine(text)
	if subjectKey(text) == "" {
		return "", errs.New(errs.CodeInvalidArgument, "there is nothing to remember")
	}
	if utf8.RuneCountInString(text) > maxText {
		return "", errs.New(errs.CodeInvalidArgument, "that is too long to remember; keep it under %d characters", maxText)
	}
	return text, nil
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// subjectKey makes "Wall Hooks" and "wall hook" the same thing.
func subjectKey(text string) string {
	key := strings.TrimRight(strings.ToLower(oneLine(text)), ".!")
	if short := strings.TrimSuffix(key, "s"); short != "" {
		return short
	}
	return key
}
