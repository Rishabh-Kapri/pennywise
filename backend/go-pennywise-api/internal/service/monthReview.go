package service

import (
	"context"
	"math"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/google/uuid"
)

// MonthReviews looks back at a month: its plan, what changed, what was spent
// and which categories ended below zero.
type MonthReviews struct {
	Repo repository.MonthReviewRepository
}

func (s MonthReviews) Get(ctx context.Context, month string) (model.MonthReview, error) {
	if !monthPattern.MatchString(month) {
		return model.MonthReview{}, ErrInvalidPeriod
	}
	review, err := s.Repo.MonthReview(ctx, utils.MustBudgetID(ctx), month)
	suggestCovers(&review)
	return review, err
}

func (s MonthReviews) Detail(ctx context.Context, month string, category uuid.UUID) (model.MonthDetail, error) {
	if !monthPattern.MatchString(month) {
		return model.MonthDetail{}, ErrInvalidPeriod
	}
	return s.Repo.MonthDetail(ctx, utils.MustBudgetID(ctx), category, month)
}

func (s MonthReviews) MarkReviewed(ctx context.Context, month string) error {
	if !monthPattern.MatchString(month) {
		return ErrInvalidPeriod
	}
	var user *uuid.UUID
	if id, err := utils.UserIDFromContext(ctx); err == nil {
		user = &id
	}
	return s.Repo.MarkReviewed(ctx, utils.MustBudgetID(ctx), user, month)
}

func paise(v float64) float64 { return math.Round(v*100) / 100 }

// suggestCovers picks one source for each overspent category: money not
// assigned yet, else whoever covered it most often before, else whoever has
// the most to spare. A source only offers what it can lose, once.
func suggestCovers(review *model.MonthReview) {
	free := map[uuid.UUID]float64{}
	for _, l := range review.Lines {
		if l.Free > 0 {
			free[l.ID] = paise(l.Free)
		}
	}
	ready := review.ReadyToAssign
	for i := range review.Lines {
		line := &review.Lines[i]
		short := paise(-line.Closing)
		if short <= 0 {
			continue
		}
		if ready >= short {
			ready = paise(ready - short)
			line.Cover = &model.CoverSuggestion{Name: "Ready to Assign", Amount: short, Leaves: ready}
			continue
		}
		var best *model.MonthLine
		better := func(a, b *model.MonthLine) bool {
			if fullA, fullB := free[a.ID] >= short, free[b.ID] >= short; fullA != fullB {
				return fullA
			}
			if line.Sources[a.ID] != line.Sources[b.ID] {
				return line.Sources[a.ID] > line.Sources[b.ID]
			}
			return free[a.ID] > free[b.ID]
		}
		for j := range review.Lines {
			from := &review.Lines[j]
			if free[from.ID] > 0 && (best == nil || better(from, best)) {
				best = from
			}
		}
		if best == nil {
			continue
		}
		amount := math.Min(short, free[best.ID])
		free[best.ID] = paise(free[best.ID] - amount)
		id := best.ID
		line.Cover = &model.CoverSuggestion{From: &id, Name: best.Name, Amount: amount, Leaves: free[best.ID]}
	}
}
