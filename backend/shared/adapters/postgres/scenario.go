package postgres

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type scenarioRepo struct{ BaseRepository }

func NewScenarioRepository(pool *pgxpool.Pool) repository.ScenarioRepository {
	return &scenarioRepo{BaseRepository: NewBaseRepository(pool)}
}

func (r *scenarioRepo) Scenarios(ctx context.Context, b uuid.UUID) ([]model.Scenario, error) {
	out := []model.Scenario{}
	err := r.Executor(ctx).QueryRow(ctx, `SELECT coalesce(jsonb_agg(jsonb_build_object('id',id,'name',name,'items',items) ORDER BY updated_at DESC),'[]') FROM plan_scenarios WHERE budget_id=$1`, b).Scan(&out)
	return out, err
}

func (r *scenarioRepo) SaveScenario(ctx context.Context, b uuid.UUID, s model.Scenario, create bool) error {
	sql := `UPDATE plan_scenarios SET name=$3,items=$4,updated_at=now() WHERE id=$1 AND budget_id=$2`
	if create {
		sql = `INSERT INTO plan_scenarios(id,budget_id,name,items) VALUES($1,$2,$3,$4)`
	}
	tag, err := r.Executor(ctx).Exec(ctx, sql, s.ID, b, s.Name, s.Items)
	if err == nil && tag.RowsAffected() == 0 {
		return notFoundError("scenario")
	}
	return err
}

func (r *scenarioRepo) DeleteScenario(ctx context.Context, b, id uuid.UUID) error {
	tag, err := r.Executor(ctx).Exec(ctx, `DELETE FROM plan_scenarios WHERE id=$1 AND budget_id=$2`, id, b)
	if err == nil && tag.RowsAffected() == 0 {
		return notFoundError("scenario")
	}
	return err
}
