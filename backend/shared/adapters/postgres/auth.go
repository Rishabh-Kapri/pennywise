package postgres

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type authRepo struct {
	BaseRepository
}

func NewAuthRepository(pool *pgxpool.Pool) repository.AuthRepository {
	return &authRepo{BaseRepository: NewBaseRepository(pool)}
}

func (r *authRepo) FindByID(ctx context.Context, id uuid.UUID) (*model.AuthUser, error) {
	var user model.AuthUser
	err := r.Executor(ctx).QueryRow(
		ctx,
		`SELECT id, token_version, refresh_token_hash, created_at, updated_at FROM auth_users WHERE id = $1 AND deleted = false`,
		id,
	).
		Scan(&user.ID, &user.TokenVersion, &user.RefreshTokenHash, &user.CreatedAt, &user.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, repository.ErrUserNotFound
		}
		return nil, err
	}
	return &user, nil
}

func (r *authRepo) GetUserWithProviders(ctx context.Context, id uuid.UUID) (*model.CurrentAuthUserResponse, error) {
	rows, err := r.Executor(ctx).Query(
		ctx,
		`SELECT
			au.id,
			au.created_at,
			au.updated_at,
			ap.provider_type,
			ap.provider_id,
			ap.oauth_client_type,
			ap.verified_at
		FROM auth_users au
		LEFT JOIN auth_providers ap ON ap.auth_user_id = au.id
		WHERE au.id = $1 AND au.deleted = false
		ORDER BY ap.verified_at ASC NULLS LAST`,
		id,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var user *model.CurrentAuthUserResponse
	for rows.Next() {
		var userID uuid.UUID
		var userCreatedAt time.Time
		var userUpdatedAt time.Time
		var providerType sql.NullString
		var providerID sql.NullString
		var oauthClientType sql.NullString
		var verifiedAt sql.NullTime

		if err := rows.Scan(
			&userID,
			&userCreatedAt,
			&userUpdatedAt,
			&providerType,
			&providerID,
			&oauthClientType,
			&verifiedAt,
		); err != nil {
			return nil, err
		}

		if user == nil {
			user = &model.CurrentAuthUserResponse{
				ID:        userID,
				CreatedAt: userCreatedAt,
				UpdatedAt: userUpdatedAt,
				Providers: []model.AuthProviderUserResponse{},
			}
		}

		if !providerType.Valid || !providerID.Valid {
			continue
		}

		provider := model.AuthProviderUserResponse{
			ProviderType: model.AuthProviderType(providerType.String),
			ProviderID:   providerID.String,
		}
		if oauthClientType.Valid {
			provider.OAuthClientType = model.NormalizeGoogleOAuthClientType(model.GoogleOAuthClientType(oauthClientType.String))
		}
		if verifiedAt.Valid {
			provider.VerifiedAt = verifiedAt.Time
		}
		user.Providers = append(user.Providers, provider)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if user == nil {
		return nil, repository.ErrUserNotFound
	}

	return user, nil
}

func (r *authRepo) CreateUser(ctx context.Context) (*model.AuthUser, error) {
	var user model.AuthUser
	err := r.Executor(ctx).QueryRow(
		ctx,
		`INSERT INTO auth_users (token_version) VALUES (1)
		 RETURNING id, token_version, refresh_token_hash, created_at, updated_at`,
	).Scan(&user.ID, &user.TokenVersion, &user.RefreshTokenHash, &user.CreatedAt, &user.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (r *authRepo) UpdateTokenVersion(ctx context.Context, id uuid.UUID) error {
	_, err := r.Executor(ctx).Exec(
		ctx,
		`UPDATE auth_users SET token_version = token_version + 1, updated_at = NOW() WHERE id = $1 AND deleted = false`,
		id,
	)
	return err
}

func (r *authRepo) GetTokenVersion(ctx context.Context, id uuid.UUID) (int, error) {
	var tokenVersion int
	err := r.Executor(ctx).QueryRow(
		ctx,
		`SELECT token_version FROM auth_users WHERE id = $1 AND deleted = false`,
		id,
	).Scan(&tokenVersion)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, repository.ErrUserNotFound
		}
		return 0, err
	}
	return tokenVersion, nil
}

func (r *authRepo) CreateRefreshSession(ctx context.Context, session *model.RefreshSession) error {
	return r.Executor(ctx).QueryRow(
		ctx,
		`INSERT INTO refresh_sessions (id, user_id, token_hash, expires_at)
		 VALUES ($1, $2, $3, $4) RETURNING created_at`,
		session.ID, session.UserID, session.TokenHash, session.ExpiresAt,
	).Scan(&session.CreatedAt)
}

func (r *authRepo) GetRefreshSession(ctx context.Context, id uuid.UUID) (*model.RefreshSession, error) {
	var s model.RefreshSession
	err := r.Executor(ctx).QueryRow(
		ctx,
		`SELECT id, user_id, token_hash, previous_hash, rotated_at, expires_at, revoked_at, created_at
		 FROM refresh_sessions WHERE id = $1`,
		id,
	).Scan(&s.ID, &s.UserID, &s.TokenHash, &s.PreviousHash, &s.RotatedAt, &s.ExpiresAt, &s.RevokedAt, &s.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, repository.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *authRepo) RotateRefreshSession(
	ctx context.Context, id uuid.UUID, oldHash, newHash string, expiresAt time.Time,
) (bool, error) {
	tag, err := r.Executor(ctx).Exec(
		ctx,
		`UPDATE refresh_sessions
		 SET previous_hash = token_hash, token_hash = $3, rotated_at = NOW(), expires_at = $4
		 WHERE id = $1 AND token_hash = $2 AND revoked_at IS NULL AND expires_at > clock_timestamp()`,
		id, oldHash, newHash, expiresAt,
	)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func (r *authRepo) RevokeRefreshSession(ctx context.Context, id uuid.UUID) error {
	_, err := r.Executor(ctx).Exec(
		ctx,
		`UPDATE refresh_sessions SET revoked_at = NOW() WHERE id = $1 AND revoked_at IS NULL`,
		id,
	)
	return err
}

func (r *authRepo) RevokeUserRefreshSessions(ctx context.Context, userID uuid.UUID) error {
	_, err := r.Executor(ctx).Exec(
		ctx,
		`UPDATE refresh_sessions SET revoked_at = NOW() WHERE user_id = $1 AND revoked_at IS NULL`,
		userID,
	)
	return err
}
