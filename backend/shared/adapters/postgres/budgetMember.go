package postgres

import (
	"context"
	"errors"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type budgetMemberRepo struct {
	BaseRepository
}

func NewBudgetMemberRepository(pool *pgxpool.Pool) repository.BudgetMemberRepository {
	return &budgetMemberRepo{BaseRepository: NewBaseRepository(pool)}
}

func (r *budgetMemberRepo) Role(ctx context.Context, budgetID, userID uuid.UUID) (model.BudgetRole, error) {
	return queryValue[model.BudgetRole](ctx, r, `
			SELECT m.role
			FROM budget_members m
			JOIN budgets b ON b.id = m.budget_id AND b.deleted = FALSE
			WHERE m.budget_id = $1 AND m.user_id = $2
		`, budgetID, userID)
}

// googleIdentity is the newest live Google login of the user in the outer
// query's m.user_id, for showing who a member is.
const googleIdentity = `
	LEFT JOIN LATERAL (
		SELECT gpu.name, gpu.email, gpu.picture
		FROM auth_providers ap
		JOIN google_provider_users gpu
		  ON gpu.id = ap.provider_id AND gpu.oauth_client_type = ap.oauth_client_type
		 AND gpu.deleted IS NOT TRUE
		WHERE ap.auth_user_id = m.user_id AND ap.provider_type = 'google' AND ap.deleted IS NOT TRUE
		ORDER BY gpu.updated_at DESC
		LIMIT 1
	) g ON TRUE`

func (r *budgetMemberRepo) List(ctx context.Context, budgetID uuid.UUID) ([]model.BudgetMember, error) {
	return queryList(ctx, r, byName[model.BudgetMember], `
			SELECT m.user_id, m.role, COALESCE(g.name, '') AS name, COALESCE(lower(g.email), '') AS email,
			       COALESCE(g.picture, '') AS picture, m.created_at
			FROM budget_members m`+googleIdentity+`
			WHERE m.budget_id = $1
			ORDER BY (m.role = 'owner') DESC, m.created_at
		`, budgetID)
}

func (r *budgetMemberRepo) Add(
	ctx context.Context,
	budgetID, userID uuid.UUID,
	role model.BudgetRole,
	invitedBy *uuid.UUID,
) (bool, error) {
	return r.execChanged(ctx, `
			INSERT INTO budget_members (budget_id, user_id, role, invited_by)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (budget_id, user_id) DO NOTHING
		`, budgetID, userID, role, invitedBy)
}

func (r *budgetMemberRepo) UpdateRole(ctx context.Context, budgetID, userID uuid.UUID, role model.BudgetRole) error {
	return r.execOne(ctx, repository.ErrNotFound, `
			UPDATE budget_members SET role = $3, updated_at = NOW()
			WHERE budget_id = $1 AND user_id = $2 AND role <> 'owner'
		`, budgetID, userID, role)
}

func (r *budgetMemberRepo) Remove(ctx context.Context, budgetID, userID uuid.UUID) error {
	return r.execOne(ctx, repository.ErrNotFound,
		`DELETE FROM budget_members WHERE budget_id = $1 AND user_id = $2 AND role <> 'owner'`, budgetID, userID,
	)
}

func (r *budgetMemberRepo) SetSelected(ctx context.Context, userID, budgetID uuid.UUID) error {
	found, err := queryValue[bool](ctx, r, `
			WITH updated AS (
				UPDATE budget_members
				SET is_selected = (budget_id = $2), updated_at = NOW()
				WHERE user_id = $1 AND (is_selected OR budget_id = $2)
				  AND EXISTS (SELECT 1 FROM budget_members WHERE user_id = $1 AND budget_id = $2)
				RETURNING budget_id
			)
			SELECT EXISTS (SELECT 1 FROM updated WHERE budget_id = $2)
		`, userID, budgetID)
	if err == nil && !found {
		return repository.ErrNotFound
	}
	return err
}

func (r *budgetMemberRepo) EmailsOfUser(ctx context.Context, userID uuid.UUID) ([]string, error) {
	return queryAll(ctx, r, pgx.RowTo[string], `
			SELECT DISTINCT lower(gpu.email)
			FROM auth_providers ap
			JOIN google_provider_users gpu
			  ON gpu.id = ap.provider_id AND gpu.oauth_client_type = ap.oauth_client_type
			 AND gpu.deleted IS NOT TRUE
			WHERE ap.auth_user_id = $1 AND ap.provider_type = 'google' AND ap.deleted IS NOT TRUE
			  AND gpu.email <> ''
		`, userID)
}

type budgetInviteRepo struct {
	BaseRepository
}

func NewBudgetInviteRepository(pool *pgxpool.Pool) repository.BudgetInviteRepository {
	return &budgetInviteRepo{BaseRepository: NewBaseRepository(pool)}
}

// openInvite is the WHERE clause for invites still open, on alias i.
const openInvite = `i.accepted_at IS NULL AND i.declined_at IS NULL AND i.revoked_at IS NULL AND i.expires_at > NOW()`

const inviteColumns = `i.id, i.budget_id, i.email, i.role, i.invited_by, i.created_at, i.expires_at, i.person_id`

func (r *budgetInviteRepo) Create(ctx context.Context, invite model.BudgetInvite) (*model.BudgetInvite, error) {
	var created *model.BudgetInvite
	err := r.InTx(ctx, func(ctx context.Context) error {
		if invite.PersonID != nil {
			if err := lockAvailablePerson(ctx, r, invite.BudgetID, *invite.PersonID); err != nil {
				return err
			}
		}
		// An expired invite still holds the unique index; close it first so
		// the same email can be invited again.
		err := r.exec(ctx, `
				UPDATE budget_invites i SET revoked_at = NOW()
				WHERE i.budget_id = $1 AND (i.email = $2 OR i.person_id = $3)
				  AND i.accepted_at IS NULL AND i.declined_at IS NULL AND i.revoked_at IS NULL
				  AND i.expires_at <= NOW()
			`, invite.BudgetID, invite.Email, invite.PersonID)
		if err != nil {
			return err
		}
		created, err = queryOne(ctx, r, byName[model.BudgetInvite], `
				INSERT INTO budget_invites AS i (budget_id, email, role, invited_by, expires_at, person_id)
				VALUES ($1, $2, $3, $4, $5, $6)
				RETURNING `+inviteColumns,
			invite.BudgetID, invite.Email, invite.Role, invite.InvitedBy, invite.ExpiresAt, invite.PersonID)
		return err
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		if pgErr.ConstraintName == "budget_invites_open_person" {
			return nil, repository.ErrPersonUnavailable
		}
		return nil, repository.ErrInviteExists
	}
	if err != nil {
		return nil, err
	}
	return created, nil
}

func (r *budgetInviteRepo) ListByBudget(ctx context.Context, budgetID uuid.UUID) ([]model.BudgetInvite, error) {
	return queryList(ctx, r, byName[model.BudgetInvite], `
			SELECT `+inviteColumns+`
			FROM budget_invites i
			WHERE i.budget_id = $1 AND `+openInvite+`
			ORDER BY i.created_at DESC
		`, budgetID)
}

func (r *budgetInviteRepo) ListForEmails(ctx context.Context, emails []string) ([]model.BudgetInvite, error) {
	if len(emails) == 0 {
		return []model.BudgetInvite{}, nil
	}
	return queryList(ctx, r, byName[model.BudgetInvite], `
			SELECT `+inviteColumns+`, b.name AS budget_name, COALESCE(g.name, '') AS inviter_name
			FROM budget_invites i
			JOIN budgets b ON b.id = i.budget_id AND b.deleted = FALSE
			-- googleIdentity reads m.user_id: here, the inviter.
			CROSS JOIN LATERAL (SELECT i.invited_by AS user_id) m`+googleIdentity+`
			WHERE i.email = ANY($1) AND `+openInvite+`
			ORDER BY i.created_at DESC
		`, emails)
}

func (r *budgetInviteRepo) GetOpen(ctx context.Context, id uuid.UUID) (*model.BudgetInvite, error) {
	return queryOne(ctx, r, byName[model.BudgetInvite], `
			SELECT `+inviteColumns+`
			FROM budget_invites i
			JOIN budgets b ON b.id = i.budget_id AND b.deleted = FALSE
			WHERE i.id = $1 AND `+openInvite, id)
}

func (r *budgetInviteRepo) MarkAccepted(ctx context.Context, id, userID uuid.UUID) error {
	return r.execOne(ctx, repository.ErrNotFound, `
		UPDATE budget_invites i SET accepted_at = NOW(), accepted_by = $2
		WHERE i.id = $1 AND `+openInvite, id, userID)
}

func (r *budgetInviteRepo) MarkDeclined(ctx context.Context, id uuid.UUID) error {
	return r.execOne(ctx, repository.ErrNotFound, `
		UPDATE budget_invites i SET declined_at = NOW()
		WHERE i.id = $1 AND `+openInvite, id)
}

func (r *budgetInviteRepo) Revoke(ctx context.Context, budgetID, id uuid.UUID) error {
	return r.execOne(ctx, repository.ErrNotFound, `
		UPDATE budget_invites i SET revoked_at = NOW()
		WHERE i.id = $1 AND i.budget_id = $2 AND `+openInvite, id, budgetID)
}

func (r *budgetInviteRepo) RevokeForEmails(ctx context.Context, budgetID uuid.UUID, emails []string) error {
	if len(emails) == 0 {
		return nil
	}
	return r.exec(ctx, `
			UPDATE budget_invites i SET revoked_at = NOW()
			WHERE i.budget_id = $1 AND i.email = ANY($2)
			  AND i.accepted_at IS NULL AND i.declined_at IS NULL AND i.revoked_at IS NULL
		`, budgetID, emails)
}
