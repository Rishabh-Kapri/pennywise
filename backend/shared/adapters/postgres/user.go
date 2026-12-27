package postgres

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type userRepo struct {
	BaseRepository
}

func NewUserRepository(pool *pgxpool.Pool) repository.UserRepository {
	return &userRepo{BaseRepository: NewBaseRepository(pool)}
}

func (r *userRepo) Search(ctx context.Context, budgetId uuid.UUID, query string) ([]model.User, error) {
	return queryAll(ctx, r, byName[model.User],
		`SELECT id, budget_id, email, history_id, gmail_refresh_token, created_at, updated_at FROM users WHERE budget_id = $1 AND email LIKE $2`,
		budgetId, "%"+query+"%",
	)
}

func (r *userRepo) Update(ctx context.Context, budgetId uuid.UUID, user model.User) (*model.User, error) {
	return queryOne(ctx, r, byName[model.User], `UPDATE users SET
		  history_id=$1,
		  updated_at=NOW()
		WHERE budget_id = $2 AND email = $3
		RETURNING id, budget_id, email, history_id, gmail_refresh_token, created_at, updated_at`,
		user.HistoryID, budgetId, user.Email,
	)
}
