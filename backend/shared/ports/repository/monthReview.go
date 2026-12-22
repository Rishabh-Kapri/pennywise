package repository

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
)

type MonthReviewRepository interface {
	// MonthReview compares a month's plan with its spending. Suggestions are
	// left to the service.
	MonthReview(ctx context.Context, budget uuid.UUID, month string) (model.MonthReview, error)
	MonthDetail(ctx context.Context, budget, category uuid.UUID, month string) (model.MonthDetail, error)
	MarkReviewed(ctx context.Context, budget uuid.UUID, user *uuid.UUID, month string) error
	// Overspent counts the month's categories below zero, or 0 once reviewed.
	Overspent(ctx context.Context, budget uuid.UUID, month string) (int, error)
}
