package postgres

import (
	"context"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type googleProviderRepo struct {
	BaseRepository
}

func NewGoogleProviderRepository(pool *pgxpool.Pool) repository.GoogleProviderRepository {
	return &googleProviderRepo{BaseRepository: NewBaseRepository(pool)}
}

// Create inserts an auth_providers row and a google_provider_users row within the given transaction.
func (r *googleProviderRepo) Create(
	ctx context.Context,
	authUserID uuid.UUID,
	googleID string,
	oauthClientType model.GoogleOAuthClientType,
	name string,
	picture string,
	email string,
) (*model.UserWithCredentials, error) {
	oauthClientType = model.NormalizeGoogleOAuthClientType(oauthClientType)
	// 1. Create auth_providers linking auth_user to google provider. Lookups
	// skip soft-deleted rows but the unique index still counts them, so a
	// plain INSERT would fail forever once a row for this (google id, client
	// type) has existed; resurrect and reattach it instead.
	err := r.exec(ctx, `INSERT INTO auth_providers (auth_user_id, provider_type, provider_id, oauth_client_type, verified_at)
		 VALUES ($1, 'google', $2, $3, $4)
		 ON CONFLICT (provider_id, oauth_client_type) DO UPDATE SET
		   auth_user_id = EXCLUDED.auth_user_id,
		   verified_at = EXCLUDED.verified_at,
		   deleted = false,
		   updated_at = now()`, authUserID, googleID, oauthClientType, time.Now())
	if err != nil {
		return nil, err
	}

	// 2. Create google_provider_users with provider-specific data.
	login, err := queryOne(ctx, r, byName[model.GoogleProviderUser], `
		 INSERT INTO google_provider_users (id, oauth_client_type, name, picture, email)
		 VALUES ($1, $2, $3, $4, $5)
		 ON CONFLICT (id, oauth_client_type) DO UPDATE SET
		   name = EXCLUDED.name,
		   picture = EXCLUDED.picture,
		   email = EXCLUDED.email,
		   deleted = false,
		   updated_at = now()
		 RETURNING id, oauth_client_type, name, picture, email, created_at, updated_at`,
		googleID, oauthClientType, name, picture, email)
	if err != nil {
		return nil, err
	}

	return &model.UserWithCredentials{
		AuthUser:       &model.AuthUser{ID: authUserID},
		GoogleProvider: login,
	}, nil
}

func (r *googleProviderRepo) GetUserByGoogleID(
	ctx context.Context,
	googleID string,
) (*model.UserWithCredentials, error) {
	return r.getUserByGoogleID(ctx, googleID, "")
}

func (r *googleProviderRepo) GetUserByGoogleIDAndClientType(
	ctx context.Context,
	googleID string,
	oauthClientType model.GoogleOAuthClientType,
) (*model.UserWithCredentials, error) {
	return r.getUserByGoogleID(ctx, googleID, model.NormalizeGoogleOAuthClientType(oauthClientType))
}

func (r *googleProviderRepo) getUserByGoogleID(
	ctx context.Context,
	googleID string,
	oauthClientType model.GoogleOAuthClientType,
) (*model.UserWithCredentials, error) {
	query := `
		  SELECT
		    au.id, au.token_version, au.refresh_token_hash, au.created_at, au.updated_at,
		    gpu.id, gpu.oauth_client_type, gpu.name, gpu.picture, gpu.email, gpu.created_at, gpu.updated_at
		  FROM auth_users au
		  JOIN auth_providers ap ON au.id = ap.auth_user_id
		  JOIN google_provider_users gpu on ap.provider_id = gpu.id AND ap.oauth_client_type = gpu.oauth_client_type
		  WHERE ap.provider_type = 'google' AND ap.provider_id = $1 AND gpu.deleted = FALSE AND ap.deleted = FALSE`
	args := []any{googleID}
	if oauthClientType != "" {
		query += ` AND ap.oauth_client_type = $2`
		args = append(args, oauthClientType)
	}
	query += ` ORDER BY ap.verified_at ASC NULLS LAST LIMIT 1`

	var user model.AuthUser
	var login model.GoogleProviderUser
	err := r.Executor(ctx).QueryRow(ctx, query, args...).Scan(
		&user.ID, &user.TokenVersion, &user.RefreshTokenHash, &user.CreatedAt, &user.UpdatedAt,
		&login.ID, &login.OAuthClientType, &login.Name, &login.Picture, &login.Email, &login.CreatedAt, &login.UpdatedAt,
	)
	if err != nil {
		return nil, orNotFound(err, repository.ErrUserNotFound)
	}
	return &model.UserWithCredentials{AuthUser: &user, GoogleProvider: &login}, nil
}

func (r *googleProviderRepo) UpdateUserByGoogleIDAndClientType(
	ctx context.Context,
	googleID string,
	oauthClientType model.GoogleOAuthClientType,
	data *model.GoogleProviderUser,
) error {
	oauthClientType = model.NormalizeGoogleOAuthClientType(oauthClientType)
	logger.Logger(ctx).Info("updating user", "googleID", googleID, "oauthClientType", oauthClientType, "data", data)
	if data.Name == "" && data.Picture == "" {
		return nil
	}
	return r.exec(ctx, `
		UPDATE google_provider_users
		SET name = COALESCE(NULLIF($3, ''), name), picture = COALESCE(NULLIF($4, ''), picture), updated_at = $5
		WHERE id = $1 AND oauth_client_type = $2 AND deleted = FALSE`,
		googleID, oauthClientType, data.Name, data.Picture, time.Now())
}
