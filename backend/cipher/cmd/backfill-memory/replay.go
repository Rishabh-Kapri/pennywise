package main

import (
	"fmt"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/memory"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"

	"github.com/google/uuid"
)

type score struct{ right, all int }

func (s *score) add(right bool) {
	s.all++
	if right {
		s.right++
	}
}

func (s score) String() string {
	if s.all == 0 {
		return "none"
	}
	return fmt.Sprintf("%3.0f%% (%d of %d)", 100*float64(s.right)/float64(s.all), s.right, s.all)
}

type outcome struct {
	payments, fresh int
	latest          score // the merchant's latest answer wins, as counterparty_aliases did
	// AfterOneOff: payments filed wrongly because the one before was an exception.
	afterOneOff int
	// Where memory has an answer, and the latest answer on the same payments.
	memory, latestSame score
	// Where it leaves it to the model: the latest answer, and the guess made at
	// the time, where there was one.
	latestOpen, guessOpen score
	// All of them, taking the guess where memory has none and there was one.
	withGuess, latestWithGuess score
}

// replay files each payment, oldest first, knowing only the ones before it.
func replay(payments []model.MemoryPayment, since time.Time) outcome {
	var o outcome
	_, byKey := memory.Answers(uuid.Nil, payments)
	for _, answers := range byKey {
		for i, f := range answers {
			if f.CreatedAt.Before(since) {
				continue
			}
			o.payments++
			if i == 0 {
				o.fresh++
				continue
			}
			before := make([]model.MemoryFeedback, 0, i)
			for n := i - 1; n >= 0; n-- {
				b := answers[n]
				b.Applies = "" // nobody had said so then
				b.UserID = uuid.Nil
				before = append(before, b)
			}
			latest := *before[0].CategoryID == *f.CategoryID
			o.latest.add(latest)
			if !latest && len(before) > 1 && *before[1].CategoryID == *f.CategoryID {
				o.afterOneOff++
			}
			guessed := f.SuggestedCategoryID != nil
			guess := guessed && *f.SuggestedCategoryID == *f.CategoryID
			if where, ok := memory.Settled(before); ok {
				o.memory.add(where == *f.CategoryID)
				o.latestSame.add(latest)
				o.withGuess.add(where == *f.CategoryID)
				o.latestWithGuess.add(latest)
				continue
			}
			o.latestOpen.add(latest)
			if guessed {
				o.guessOpen.add(guess)
				o.withGuess.add(guess)
				o.latestWithGuess.add(latest)
			}
		}
	}
	return o
}

func report(o outcome) {
	fmt.Printf("  %d confirmed payments, %d at a merchant seen before\n", o.payments, o.payments-o.fresh)
	fmt.Printf("  latest answer wins (before):   %s\n", o.latest)
	fmt.Printf("  wrong right after a one-off:   %d\n", o.afterOneOff)
	fmt.Printf("  memory has an answer:          %s, latest on the same: %s\n", o.memory, o.latestSame)
	fmt.Printf("  memory leaves it to the model: latest %s, guess made then %s\n", o.latestOpen, o.guessOpen)
	fmt.Printf("  memory, with that guess:       %s, latest on the same: %s\n", o.withGuess, o.latestWithGuess)
}
