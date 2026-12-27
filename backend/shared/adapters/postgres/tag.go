package postgres

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type tagRepo struct {
	BaseRepository
}

func NewTagRepository(pool *pgxpool.Pool) repository.TagRepository {
	return &tagRepo{BaseRepository: NewBaseRepository(pool)}
}

func (r *tagRepo) GetAll(ctx context.Context, budgetId uuid.UUID) ([]model.Tag, error) {
	return queryAll(ctx, r, byName[model.Tag], `
		SELECT id, name, budget_id, color, created_at, updated_at
		FROM tags WHERE budget_id = $1 AND deleted = FALSE
		ORDER BY name ASC`, budgetId)
}

func (r *tagRepo) Search(ctx context.Context, budgetId uuid.UUID, query string) ([]model.Tag, error) {
	return queryAll(ctx, r, byName[model.Tag], `SELECT id, name, budget_id, color, created_at, updated_at FROM tags
		 WHERE budget_id = $1 AND deleted = FALSE AND LOWER(name) LIKE LOWER('%' || $2 || '%')
		 ORDER BY name ASC`, budgetId, query)
}

func (r *tagRepo) GetById(ctx context.Context, budgetId, id uuid.UUID) (*model.Tag, error) {
	return queryOne(ctx, r, byName[model.Tag], `
		SELECT id, name, budget_id, color, created_at, updated_at
		FROM tags
		WHERE id = $1 AND budget_id = $2 AND deleted = FALSE
		`, id, budgetId)
}

func (r *tagRepo) Create(ctx context.Context, tag model.Tag) (*model.Tag, error) {
	return queryOne(ctx, r, byName[model.Tag], `
		INSERT INTO tags (name, budget_id, color, deleted, created_at, updated_at)
		VALUES ($1, $2, $3, FALSE, NOW(), NOW())
		RETURNING id, name, budget_id, color, created_at, updated_at
		`, tag.Name, tag.BudgetID, tag.Color)
}

func (r *tagRepo) Update(ctx context.Context, budgetId uuid.UUID, id uuid.UUID, tag model.Tag) error {
	return r.execOne(ctx, notFoundError("Tag"), `UPDATE tags SET
		   name = $1,
		   color = $2,
		   updated_at = NOW()
		WHERE id = $3 AND budget_id = $4 AND deleted = FALSE`, tag.Name, tag.Color, id, budgetId)
}

func (r *tagRepo) DeleteById(ctx context.Context, budgetId uuid.UUID, id uuid.UUID) error {
	return r.execOne(ctx, notFoundError("Tag"), `UPDATE tags SET
		   deleted = TRUE,
		   updated_at = NOW()
		WHERE id = $1 AND budget_id = $2`, id, budgetId)
}
