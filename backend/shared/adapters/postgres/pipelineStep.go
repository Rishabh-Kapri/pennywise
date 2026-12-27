package postgres

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type pipelineStepRepo struct {
	BaseRepository
}

func NewPipelineStepRepository(pool *pgxpool.Pool) repository.PipelineStepRepository {
	return &pipelineStepRepo{BaseRepository: NewBaseRepository(pool)}
}

const pipelineStepColumns = `budget_id, pipeline, step, adapter, model_id, fallback, enabled, updated_at`

func (r *pipelineStepRepo) ListByBudget(ctx context.Context, budgetID uuid.UUID) ([]model.PipelineStepOverride, error) {
	return queryList(ctx, r, byName[model.PipelineStepOverride], `
		SELECT `+pipelineStepColumns+`
		FROM budget_pipeline_steps
		WHERE budget_id = $1`, budgetID)
}

func (r *pipelineStepRepo) ListByBudgetAndPipeline(
	ctx context.Context,
	budgetID uuid.UUID,
	pipeline string,
) ([]model.PipelineStepOverride, error) {
	return queryList(ctx, r, byName[model.PipelineStepOverride], `
		SELECT `+pipelineStepColumns+`
		FROM budget_pipeline_steps
		WHERE budget_id = $1 AND pipeline = $2`, budgetID, pipeline)
}

func (r *pipelineStepRepo) Upsert(ctx context.Context, in model.PipelineStepOverride) (*model.PipelineStepOverride, error) {
	return queryOne(ctx, r, byName[model.PipelineStepOverride], `
		INSERT INTO budget_pipeline_steps (budget_id, pipeline, step, adapter, model_id, fallback, enabled)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (budget_id, pipeline, step) DO UPDATE SET
			adapter    = EXCLUDED.adapter,
			model_id   = EXCLUDED.model_id,
			fallback   = EXCLUDED.fallback,
			enabled    = EXCLUDED.enabled,
			updated_at = now()
		RETURNING `+pipelineStepColumns,
		in.BudgetID, in.Pipeline, in.Step, in.Adapter, in.ModelID, in.Fallback, in.Enabled)
}

func (r *pipelineStepRepo) Delete(ctx context.Context, budgetID uuid.UUID, pipeline, step string) error {
	return r.exec(ctx, `
		DELETE FROM budget_pipeline_steps WHERE budget_id = $1 AND pipeline = $2 AND step = $3
	`, budgetID, pipeline, step)
}
