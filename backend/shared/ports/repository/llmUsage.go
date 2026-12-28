package repository

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

// LLMUsageRepository stores one row per model call (table llm_usage).
type LLMUsageRepository interface {
	// Record saves the call and, if it has one, its Request.
	Record(ctx context.Context, usage model.LLMUsage) error
	// Requests are what the run's message steps sent, oldest first.
	Requests(ctx context.Context, budgetID, runID uuid.UUID) ([]model.LLMSentRequest, error)
	// Summary totals the budget's calls since since, with days counted in
	// the IANA zone tz.
	Summary(ctx context.Context, budgetID uuid.UUID, since time.Time, tz string) (model.LLMUsageSummary, error)
}
