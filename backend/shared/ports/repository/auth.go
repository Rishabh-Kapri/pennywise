package repository

import (
	"context"
	"errors"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
)

var ErrUserNotFound = errors.New("user not found")

// AuthUserRepository holds sign-in accounts.
type AuthUserRepository interface {
	CreateUser(ctx context.Context) (*model.AuthUser, error)
	FindByID(ctx context.Context, id uuid.UUID) (*model.AuthUser, error)
	GetUserWithProviders(ctx context.Context, id uuid.UUID) (*model.CurrentAuthUserResponse, error)
	UpdateTokenVersion(ctx context.Context, id uuid.UUID) error
	GetTokenVersion(ctx context.Context, id uuid.UUID) (int, error)
}

// RefreshSessionRepository holds one session per signed-in device.
type RefreshSessionRepository interface {
	// Refresh sessions: one per signed-in device, holding a hash of its
	// current refresh token.
	CreateRefreshSession(ctx context.Context, session *model.RefreshSession) error
	// GetRefreshSession returns ErrNotFound for an unknown id.
	GetRefreshSession(ctx context.Context, id uuid.UUID) (*model.RefreshSession, error)
	// RotateRefreshSession swaps oldHash for newHash, keeping oldHash as the
	// previous hash. It reports false when the session is revoked or its
	// current hash is no longer oldHash (another request rotated it first).
	RotateRefreshSession(ctx context.Context, id uuid.UUID, oldHash, newHash string, expiresAt time.Time) (bool, error)
	RevokeRefreshSession(ctx context.Context, id uuid.UUID) error
	RevokeUserRefreshSessions(ctx context.Context, userID uuid.UUID) error
}

type AuthRepository interface {
	AuthUserRepository
	RefreshSessionRepository
}
