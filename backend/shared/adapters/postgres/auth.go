package postgres

import (
	"context"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type authRepo struct {
	authUserRepo
	refreshSessionRepo
}

type authUserRepo struct {
	BaseRepository
}

func NewAuthRepository(pool *pgxpool.Pool) repository.AuthRepository {
	base := NewBaseRepository(pool)
	return &authRepo{authUserRepo{base}, refreshSessionRepo{base}}
}

func (r *authUserRepo) FindByID(ctx context.Context, id uuid.UUID) (*model.AuthUser, error) {
	user, err := queryOne(ctx, r, byName[model.AuthUser], `
		SELECT id, token_version, refresh_token_hash, created_at, updated_at
		FROM auth_users WHERE id = $1 AND deleted = false`, id)
	return user, orNotFound(err, repository.ErrUserNotFound)
}

func (r *authUserRepo) GetUserWithProviders(ctx context.Context, id uuid.UUID) (*model.CurrentAuthUserResponse, error) {
	type loginRow struct {
		ID              uuid.UUID
		CreatedAt       time.Time
		UpdatedAt       time.Time
		ProviderType    *model.AuthProviderType
		ProviderID      *string
		OAuthClientType *model.GoogleOAuthClientType
		VerifiedAt      *time.Time
	}
	logins, err := queryAll(ctx, r, byName[loginRow], `
		SELECT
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
		ORDER BY ap.verified_at ASC NULLS LAST`, id)
	if err != nil {
		return nil, err
	}
	if len(logins) == 0 {
		return nil, repository.ErrUserNotFound
	}

	user := &model.CurrentAuthUserResponse{
		ID:        logins[0].ID,
		CreatedAt: logins[0].CreatedAt,
		UpdatedAt: logins[0].UpdatedAt,
		Providers: []model.AuthProviderUserResponse{},
	}
	for _, login := range logins {
		if login.ProviderType == nil || login.ProviderID == nil {
			continue
		}
		provider := model.AuthProviderUserResponse{
			ProviderType: *login.ProviderType,
			ProviderID:   *login.ProviderID,
		}
		if login.OAuthClientType != nil {
			provider.OAuthClientType = model.NormalizeGoogleOAuthClientType(*login.OAuthClientType)
		}
		if login.VerifiedAt != nil {
			provider.VerifiedAt = *login.VerifiedAt
		}
		user.Providers = append(user.Providers, provider)
	}
	return user, nil
}

func (r *authUserRepo) CreateUser(ctx context.Context) (*model.AuthUser, error) {
	return queryOne(ctx, r, byName[model.AuthUser], `INSERT INTO auth_users (token_version) VALUES (1)
		 RETURNING id, token_version, refresh_token_hash, created_at, updated_at`)
}

func (r *authUserRepo) UpdateTokenVersion(ctx context.Context, id uuid.UUID) error {
	return r.exec(ctx,
		`UPDATE auth_users SET token_version = token_version + 1, updated_at = NOW() WHERE id = $1 AND deleted = false`,
		id,
	)
}

func (r *authUserRepo) GetTokenVersion(ctx context.Context, id uuid.UUID) (int, error) {
	version, err := queryValue[int](ctx, r,
		`SELECT token_version FROM auth_users WHERE id = $1 AND deleted = false`, id)
	return version, orNotFound(err, repository.ErrUserNotFound)
}
