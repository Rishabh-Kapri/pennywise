package memory

import (
	"context"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"

	"github.com/google/uuid"
)

// LearnedState is how sure something learned is.
type LearnedState string

const (
	LearnedSettled LearnedState = "settled"
	// LearnedOpen: people disagree, or someone chose differently last time.
	LearnedOpen LearnedState = "open"
	// LearnedDepends: a merchant whose category depends on the payment.
	LearnedDepends LearnedState = "depends"
)

// Learned is one thing on the "What Pennywise learned" page.
type Learned struct {
	// ID is one of its notes, to correct or forget it all by.
	ID   uuid.UUID        `json:"id"`
	Kind model.MemoryKind `json:"kind"`
	// Name is the thing, the payee, or what was said.
	Name string `json:"name"`
	// Merchant is how the bank names the payee.
	Merchant string       `json:"merchant,omitempty"`
	State    LearnedState `json:"state"`
	// Places are the categories it may go in, the only one when it is settled.
	Places    []LearnedPlace `json:"places"`
	Private   bool           `json:"private"`
	UpdatedAt time.Time      `json:"updatedAt"`
}

type LearnedPlace struct {
	CategoryID uuid.UUID `json:"categoryId"`
	Name       string    `json:"name"`
	Answers    int       `json:"answers"` // how many choices say so
}

// Learned lists what was learned that the person may see, the latest first.
func (s Service) Learned(ctx context.Context, budgetID, userID uuid.UUID) ([]Learned, error) {
	notes, err := s.Notes(ctx, budgetID, userID)
	if err != nil {
		return nil, err
	}
	type about struct {
		kind model.MemoryKind
		key  string
	}
	at := map[about]int{}
	out := []Learned{}
	for _, n := range notes {
		k := about{n.Kind, n.SubjectKey}
		i, seen := at[k]
		if !seen {
			i = len(out)
			at[k] = i
			l := Learned{ID: n.ID, Kind: n.Kind, Name: n.Body, State: LearnedSettled, Places: []LearnedPlace{}, Private: n.PrivateTo != nil, UpdatedAt: n.UpdatedAt}
			if n.Kind == model.MemoryMerchant {
				l.Name, l.Merchant = n.PayeeName, n.Body
				if n.CategoryID == nil {
					l.State = LearnedDepends
				}
			}
			out = append(out, l)
		} else {
			out[i].State = LearnedOpen
		}
		if n.CategoryID != nil {
			out[i].Places = append(out[i].Places, LearnedPlace{CategoryID: *n.CategoryID, Name: n.CategoryName, Answers: len(n.For)})
		}
	}
	return out, nil
}
