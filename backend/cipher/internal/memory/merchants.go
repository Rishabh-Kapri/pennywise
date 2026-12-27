package memory

import (
	"context"
	"slices"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils/narration"

	"github.com/google/uuid"
)

// pastChoices is how many earlier choices for a merchant predict is shown.
const pastChoices = 8

// Merchants remembers who a merchant is and where its payments belong, from the
// payments people confirmed.
type Merchants struct{ Service }

// standing is where one person's answers about a merchant leave it, newest first.
type standing struct {
	depends bool
	choices []model.MemoryFeedback // one is settled; more is unsettled
}

// stand works out one person's standing. feedback is theirs, newest first.
//
//   - An answer for one payment only counts for nothing.
//   - What they said applies from now on makes everything before it history.
//   - One answer that differs from the one before leaves it open. The next one
//     decides: the same again is a change, back to the old one an exception.
func stand(feedback []model.MemoryFeedback) standing {
	var counts []model.MemoryFeedback
	for _, f := range feedback {
		if f.Applies == model.MemoryOnce {
			continue
		}
		counts = append(counts, f)
		if f.Applies == model.MemoryDepends {
			// Whatever they chose since is one of those it depends on.
			return standing{depends: true, choices: counts}
		}
		if f.Applies == model.MemoryAlways {
			break
		}
	}
	if len(counts) == 0 {
		return standing{}
	}
	latest := *counts[0].CategoryID
	for _, before := range counts[1:min(len(counts), 3)] {
		if *before.CategoryID == latest {
			return standing{choices: counts[:1]}
		}
	}
	return standing{choices: counts[:min(len(counts), 2)]}
}

// concludeMerchant turns the feedback about a merchant, newest first, into
// notes: one when it is settled, one without a category when it depends on the
// payment, and one for each side when it is open or people disagree.
func concludeMerchant(feedback []model.MemoryFeedback) []model.MemoryNote {
	byPerson := map[uuid.UUID][]model.MemoryFeedback{}
	var people []uuid.UUID
	for _, f := range feedback {
		if _, ok := byPerson[f.UserID]; !ok {
			people = append(people, f.UserID)
		}
		byPerson[f.UserID] = append(byPerson[f.UserID], f)
	}
	var notes []model.MemoryNote
	for _, person := range people {
		at := stand(byPerson[person])
		if at.depends {
			f := at.choices[0]
			return []model.MemoryNote{{Body: f.Subject, PayeeID: f.PayeeID, For: []uuid.UUID{f.ID}}}
		}
		for _, f := range at.choices {
			if !slices.ContainsFunc(notes, func(n model.MemoryNote) bool { return *n.CategoryID == *f.CategoryID }) {
				notes = append(notes, model.MemoryNote{Body: f.Subject, PayeeID: f.PayeeID, CategoryID: f.CategoryID, For: []uuid.UUID{f.ID}})
			}
		}
	}
	return notes
}

// Settled is the category a merchant's answers, newest first, agree on.
func Settled(feedback []model.MemoryFeedback) (uuid.UUID, bool) {
	notes := concludeMerchant(feedback)
	if len(notes) != 1 || notes[0].CategoryID == nil {
		return uuid.Nil, false
	}
	return *notes[0].CategoryID, true
}

func aboutMerchant(key string) model.MemorySubject {
	return model.MemorySubject{Kind: model.MemoryMerchant, Key: key}
}

func answerFor(budgetID uuid.UUID, p model.MemoryPayment) model.MemoryFeedback {
	return model.MemoryFeedback{
		BudgetID: budgetID, UserID: p.By, TransactionID: &p.TransactionID, Kind: model.MemoryMerchant, Verdict: p.Verdict(),
		Subject: oneLine(p.Merchant), SubjectKey: p.Key, SuggestedPayeeID: p.SuggestedPayeeID, SuggestedCategoryID: p.SuggestedCategoryID,
		PayeeID: &p.PayeeID, CategoryID: &p.CategoryID,
	}
}

// Remember brings memory in line with payments as they are now, whatever
// happened to them. An answer that hasn't changed stays as it was.
func (m Merchants) Remember(ctx context.Context, budgetID uuid.UUID, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	return m.change(ctx, budgetID, func(ctx context.Context) error { return m.remember(ctx, budgetID, ids) })
}

func (m Merchants) remember(ctx context.Context, budgetID uuid.UUID, ids []uuid.UUID) error {
	payments, err := m.Store.Payments(ctx, budgetID, ids, false)
	if err != nil {
		return err
	}
	have, err := m.Store.PaymentFeedback(ctx, budgetID, ids)
	if err != nil {
		return err
	}
	same := func(f, g model.MemoryFeedback) bool {
		return *f.TransactionID == *g.TransactionID && f.SubjectKey == g.SubjectKey && *f.PayeeID == *g.PayeeID && *f.CategoryID == *g.CategoryID
	}
	var retire []uuid.UUID
	var changed []model.MemorySubject
	var add []model.MemoryFeedback
	for _, p := range payments {
		if want := answerFor(budgetID, p); !slices.ContainsFunc(have, func(f model.MemoryFeedback) bool { return same(f, want) }) {
			add = append(add, want)
			changed = append(changed, want.About())
		}
	}
	for _, f := range have {
		if !slices.ContainsFunc(payments, func(p model.MemoryPayment) bool { return same(f, answerFor(budgetID, p)) }) {
			retire = append(retire, f.ID)
			changed = append(changed, f.About())
		}
	}
	if err := m.Store.RetireFeedback(ctx, budgetID, retire); err != nil {
		return err
	}
	for _, f := range add {
		if _, err := m.Store.AddFeedback(ctx, f, nil); err != nil {
			return err
		}
	}
	return m.learn(ctx, budgetID, changed...)
}

// Catchup is what Backfill did, or would do.
type Catchup struct {
	Payments, Merchants                int
	Accepted, Corrected, Stated, Once  int
	Settled, Open, Depends, Unanswered int
}

// Backfill learns from payments confirmed in the past: those before memory
// existed (ids nil), or that a statement has just named the merchant of. Each
// answer has its payment's date. A payment memory once held an answer about is
// left alone, so running it again adds nothing and brings nothing back. dry
// only counts.
func (m Merchants) Backfill(ctx context.Context, budgetID uuid.UUID, ids []uuid.UUID, dry bool) (Catchup, error) {
	var out Catchup
	err := m.change(ctx, budgetID, func(ctx context.Context) error {
		out = Catchup{} // the transaction may run again
		payments, err := m.Store.Payments(ctx, budgetID, ids, true)
		if err != nil {
			return err
		}
		keys, answers := Answers(budgetID, payments)
		for _, key := range keys {
			for i, f := range answers[key] {
				out.count(f)
				if dry {
					continue
				}
				saved, err := m.Store.AddFeedback(ctx, f, nil)
				if err != nil {
					return err
				}
				answers[key][i] = *saved
			}
			// Together with anything learned since.
			all := newestFirst(answers[key])
			if !dry {
				if err := m.learn(ctx, budgetID, aboutMerchant(key)); err != nil {
					return err
				}
				if all, err = m.Store.FeedbackAbout(ctx, budgetID, aboutMerchant(key)); err != nil {
					return err
				}
			}
			switch notes := concludeMerchant(all); {
			case len(notes) == 0:
				out.Unanswered++
			case len(notes) > 1:
				out.Open++
			case notes[0].CategoryID == nil:
				out.Depends++
			default:
				out.Settled++
			}
		}
		out.Payments, out.Merchants = len(payments), len(keys)
		return nil
	})
	return out, err
}

func (c *Catchup) count(f model.MemoryFeedback) {
	switch f.Verdict {
	case model.MemoryAccepted:
		c.Accepted++
	case model.MemoryCorrected:
		c.Corrected++
	default:
		c.Stated++
	}
	if f.Applies == model.MemoryOnce {
		c.Once++
	}
}

// Answers turns old payments, oldest first, into answers by merchant, oldest
// first, with old exceptions marked. keys are in the order they first came.
func Answers(budgetID uuid.UUID, payments []model.MemoryPayment) (keys []string, byKey map[string][]model.MemoryFeedback) {
	byKey = map[string][]model.MemoryFeedback{}
	for i, p := range payments {
		f := answerFor(budgetID, p)
		// Payments of one day keep their order.
		f.CreatedAt = p.Date.Add(time.Duration(i) * time.Microsecond)
		if _, ok := byKey[p.Key]; !ok {
			keys = append(keys, p.Key)
		}
		byKey[p.Key] = append(byKey[p.Key], f)
	}
	for _, answers := range byKey {
		markException(answers)
	}
	return keys, byKey
}

// markException marks the one answer that differs from all the others as meant
// for that payment only, when the merchant went straight back after it.
func markException(answers []model.MemoryFeedback) {
	odd := -1
	usual := *answers[0].CategoryID
	for i, f := range answers {
		if *f.CategoryID == usual {
			continue
		}
		if odd >= 0 {
			return
		}
		odd = i
	}
	if odd > 0 && odd < len(answers)-1 {
		answers[odd].Applies = model.MemoryOnce
	}
}

func newestFirst(oldestFirst []model.MemoryFeedback) []model.MemoryFeedback {
	out := slices.Clone(oldestFirst)
	slices.Reverse(out)
	return out
}

// Keys are how a payment's merchant may be known, best first: a UPI payment by
// its address, then by name.
func Keys(e ports.ExtractedEntities) []string {
	var keys []string
	for _, merchant := range []string{
		narration.LookupMerchant(e.Channel, e.Merchant, e.VPA), narration.NormalizeMerchant(e.Merchant),
	} {
		if key := e.Channel + " | " + merchant; e.Channel != "" && merchant != "" && !slices.Contains(keys, key) {
			keys = append(keys, key)
		}
	}
	return keys
}

// Match is what memory knows about a merchant.
type Match struct {
	// Known is false when nobody ever answered about it. A merchant somebody
	// forgot is known, and has no Place.
	Known bool
	Place *model.MemoryPlace
	// CategoryID goes with Place.
	CategoryID uuid.UUID
}

// Match finds where a merchant's payments go. There is no Place while that is
// open, depends on the payment or can't be used any more.
func (m Merchants) Match(ctx context.Context, budgetID uuid.UUID, key string) (Match, error) {
	feedback, err := m.Store.FeedbackAbout(ctx, budgetID, aboutMerchant(key))
	if err != nil {
		return Match{}, err
	}
	if len(feedback) == 0 {
		knew, err := m.Store.Knew(ctx, budgetID, aboutMerchant(key))
		return Match{Known: knew}, err
	}
	notes := concludeMerchant(feedback)
	if len(notes) != 1 || notes[0].CategoryID == nil {
		return Match{Known: true}, nil
	}
	place, err := m.Store.Place(ctx, budgetID, *notes[0].PayeeID, *notes[0].CategoryID)
	if err != nil {
		return Match{}, err
	}
	if !place.Usable {
		return Match{Known: true}, nil
	}
	return Match{Known: true, Place: &place, CategoryID: *notes[0].CategoryID}, nil
}

// Past lists what people chose for the payment's merchant before, newest first.
func (m Merchants) Past(ctx context.Context, budgetID uuid.UUID, e ports.ExtractedEntities) ([]model.MemoryPast, error) {
	for _, key := range Keys(e) {
		past, err := m.Store.Past(ctx, budgetID, key, pastChoices)
		if err != nil || len(past) > 0 {
			return past, err
		}
	}
	return nil, nil
}

// Question is what to ask someone who filed a payment against what its merchant
// usually is.
type Question struct {
	Payee  string `json:"payee"`
	Usual  string `json:"usual"`  // category
	Chosen string `json:"chosen"` // category
}

// Question is nil when there is nothing to ask: the choice is no surprise, or
// they already said.
func (m Merchants) Question(ctx context.Context, budgetID, userID, transactionID uuid.UUID) (*Question, error) {
	payments, err := m.Store.Payments(ctx, budgetID, []uuid.UUID{transactionID}, false)
	if err != nil || len(payments) == 0 {
		return nil, err
	}
	p := payments[0]
	feedback, err := m.Store.FeedbackAbout(ctx, budgetID, aboutMerchant(p.Key))
	if err != nil {
		return nil, err
	}
	var others []model.MemoryFeedback
	for _, f := range feedback {
		if f.TransactionID != nil && *f.TransactionID == transactionID {
			if f.Applies != "" && *f.CategoryID == p.CategoryID {
				return nil, nil
			}
			continue
		}
		if f.UserID == userID {
			others = append(others, f)
		}
	}
	notes := concludeMerchant(others)
	if len(notes) != 1 || notes[0].CategoryID == nil || *notes[0].CategoryID == p.CategoryID {
		return nil, nil
	}
	usual, err := m.Store.Place(ctx, budgetID, *notes[0].PayeeID, *notes[0].CategoryID)
	if err != nil || !usual.Usable {
		return nil, err
	}
	chosen, err := m.Store.Place(ctx, budgetID, p.PayeeID, p.CategoryID)
	if err != nil {
		return nil, err
	}
	return &Question{Payee: chosen.PayeeName, Usual: usual.CategoryName, Chosen: chosen.CategoryName}, nil
}

// Say records what a payment's category means for its merchant's next one.
func (m Merchants) Say(ctx context.Context, budgetID, userID, transactionID uuid.UUID, applies model.MemoryApplies) error {
	if !slices.Contains([]model.MemoryApplies{model.MemoryAlways, model.MemoryOnce, model.MemoryDepends}, applies) {
		return errs.New(errs.CodeInvalidArgument, "choose just this once, from now on, or it depends")
	}
	return m.change(ctx, budgetID, func(ctx context.Context) error {
		// Its own job may not have run yet.
		if err := m.remember(ctx, budgetID, []uuid.UUID{transactionID}); err != nil {
			return err
		}
		found, err := m.Store.PaymentFeedback(ctx, budgetID, []uuid.UUID{transactionID})
		if err != nil {
			return err
		}
		if len(found) == 0 {
			return repository.ErrNotFound
		}
		// Only the person who filed it can say what they meant.
		if found[0].UserID != userID {
			return errs.New(errs.CodeInvalidArgument, "someone else filed this payment")
		}
		if err := m.Store.SetApplies(ctx, budgetID, found[0].ID, applies); err != nil {
			return err
		}
		return m.learn(ctx, budgetID, found[0].About())
	})
}

// Correct replaces what was learned with what a person says now. categoryID may
// be nil only for a merchant whose category depends on the payment.
func (m Merchants) Correct(ctx context.Context, budgetID, userID, noteID uuid.UUID, categoryID *uuid.UUID) error {
	note, err := m.Store.Note(ctx, budgetID, userID, noteID)
	if err != nil {
		return err
	}
	switch {
	case note.Kind == model.MemoryCategory && categoryID != nil:
		return m.Tell(ctx, budgetID, userID, Statement{Kind: model.MemoryCategory, Text: note.Body, CategoryID: categoryID})
	case note.Kind != model.MemoryMerchant:
		return errs.New(errs.CodeInvalidArgument, "choose a category")
	}
	return m.change(ctx, budgetID, func(ctx context.Context) error {
		f := model.MemoryFeedback{
			BudgetID: budgetID, UserID: userID, Kind: model.MemoryMerchant, Verdict: model.MemoryStated, Applies: model.MemoryAlways,
			Subject: note.Body, SubjectKey: note.SubjectKey, PayeeID: note.PayeeID, CategoryID: categoryID,
		}
		if categoryID == nil {
			f.Applies = model.MemoryDepends
			behind, err := m.Store.FeedbackAbout(ctx, budgetID, note.About())
			if err != nil {
				return err
			}
			if len(behind) == 0 {
				return repository.ErrNotFound
			}
			f.CategoryID = behind[0].CategoryID // an answer needs one
		}
		if _, err := m.Store.AddFeedback(ctx, f, nil); err != nil {
			return err
		}
		return m.learn(ctx, budgetID, note.About())
	})
}
