package postgres

import (
	"context"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"

	"github.com/google/uuid"
)

type refreshSessionRepo struct {
	BaseRepository
}

func (r *refreshSessionRepo) CreateRefreshSession(ctx context.Context, session *model.RefreshSession) error {
	return r.Executor(ctx).QueryRow(
		ctx,
		`INSERT INTO refresh_sessions (id, user_id, token_hash, expires_at)
		 VALUES ($1, $2, $3, $4) RETURNING created_at`,
		session.ID, session.UserID, session.TokenHash, session.ExpiresAt,
	).Scan(&session.CreatedAt)
}

func (r *refreshSessionRepo) GetRefreshSession(ctx context.Context, id uuid.UUID) (*model.RefreshSession, error) {
	return queryOne(ctx, r, byName[model.RefreshSession], `
		SELECT id, user_id, token_hash, previous_hash, rotated_at, expires_at, revoked_at, created_at
		FROM refresh_sessions WHERE id = $1`, id)
}

func (r *refreshSessionRepo) RotateRefreshSession(
	ctx context.Context, id uuid.UUID, oldHash, newHash string, expiresAt time.Time,
) (bool, error) {
	return r.execChanged(ctx, `UPDATE refresh_sessions
		 SET previous_hash = token_hash, token_hash = $3, rotated_at = NOW(), expires_at = $4
		 WHERE id = $1 AND token_hash = $2 AND revoked_at IS NULL AND expires_at > clock_timestamp()`,
		id, oldHash, newHash, expiresAt,
	)
}

func (r *refreshSessionRepo) RevokeRefreshSession(ctx context.Context, id uuid.UUID) error {
	return r.exec(ctx, `UPDATE refresh_sessions SET revoked_at = NOW() WHERE id = $1 AND revoked_at IS NULL`, id)
}

func (r *refreshSessionRepo) RevokeUserRefreshSessions(ctx context.Context, userID uuid.UUID) error {
	return r.exec(ctx,
		`UPDATE refresh_sessions SET revoked_at = NOW() WHERE user_id = $1 AND revoked_at IS NULL`, userID,
	)
}
