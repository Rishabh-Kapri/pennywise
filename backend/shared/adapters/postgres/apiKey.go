package postgres

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type apiKeyRepo struct {
	BaseRepository
}

const apiKeyColumns = `
	id, key_id, hashed_key, name, description, user_id, scopes, allowed_ips,
	allowed_referrers AS allowed_referers, rate_limit, created_at, expires_at, last_used_at,
	revoked_at, rotation_enabled, rotated_from_id, rotation_due_at, is_active`

func NewAPIKeyRepository(pool *pgxpool.Pool) repository.APIKeyRepository {
	return &apiKeyRepo{
		BaseRepository: NewBaseRepository(pool),
	}
}

// Create stores a new API key
func (r *apiKeyRepo) Create(ctx context.Context, key *model.APIKey) error {
	return r.Executor(ctx).QueryRow(ctx, `
		INSERT INTO api_keys (
			key_id, hashed_key, name, description, user_id, scopes, allowed_ips, allowed_referrers, rate_limit, expires_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		RETURNING id, created_at`,
		key.KeyID, key.HashedKey, key.Name, key.Description, key.UserID,
		key.Scopes, key.AllowedIPs, key.AllowedReferers, key.RateLimit, key.ExpiresAt,
	).Scan(&key.ID, &key.CreatedAt)
}

// GetAll lists a user's API keys, newest first.
func (r *apiKeyRepo) GetAll(ctx context.Context, userID uuid.UUID) ([]model.APIKey, error) {
	return queryAll(ctx, r, byName[model.APIKey],
		`SELECT `+apiKeyColumns+` FROM api_keys WHERE user_id = $1 ORDER BY created_at DESC`, userID)
}

func (r *apiKeyRepo) GetByKeyID(ctx context.Context, userID uuid.UUID, keyID string) (*model.APIKey, error) {
	return queryOne(ctx, r, byName[model.APIKey],
		`SELECT `+apiKeyColumns+` FROM api_keys WHERE key_id = $1 AND user_id = $2`, keyID, userID)
}

func (r *apiKeyRepo) Revoke(ctx context.Context, userID uuid.UUID, keyID string) error {
	return r.execOne(ctx, notFoundError("API key"), `
		UPDATE api_keys SET revoked_at = COALESCE(revoked_at, NOW()), is_active = FALSE
		WHERE key_id = $1 AND user_id = $2`, keyID, userID)
}

func (r *apiKeyRepo) GetByHash(ctx context.Context, keyHash string) (*model.APIKey, error) {
	return queryOne(ctx, r, byName[model.APIKey],
		`SELECT `+apiKeyColumns+` FROM api_keys WHERE hashed_key = $1`, keyHash)
}

func (r *apiKeyRepo) UpdateLastUsed(ctx context.Context, id uuid.UUID) error {
	return r.exec(ctx, `
		UPDATE api_keys
		SET last_used_at = NOW()
		WHERE id = $1
		`, id)
}
