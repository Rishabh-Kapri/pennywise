package postgres

import (
	"context"
	"errors"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type counterpartyAliasRepo struct {
	BaseRepository
}

func NewCounterpartyAliasRepository(pool *pgxpool.Pool) repository.CounterpartyAliasRepository {
	return &counterpartyAliasRepo{BaseRepository: NewBaseRepository(pool)}
}

func (r *counterpartyAliasRepo) FindMatch(
	ctx context.Context,
	budgetID uuid.UUID,
	channel, merchant string,
) (*model.CounterpartyAliasMatch, error) {
	var match model.CounterpartyAliasMatch
	// Only a category a transaction can be filed under: an alias to Ready to
	// Assign or a hidden category is a miss, and the message is predicted.
	err := r.Executor(ctx).QueryRow(ctx, `
		SELECT p.name, c.id, c.name, a.source::text
		FROM counterparty_aliases a
		JOIN payees p ON p.id = a.payee_id AND p.deleted = FALSE
		JOIN categories c ON c.id = a.category_id AND c.deleted = FALSE AND c.hidden = FALSE
			AND c.is_system = FALSE
		JOIN budgets b ON b.id = a.budget_id
		WHERE a.budget_id = $1 AND a.channel = $2 AND a.merchant = $3
			AND c.id IS DISTINCT FROM (b.metadata ->> 'inflowCategoryId')::uuid
			AND (c.category_group_id = (b.metadata ->> 'ccGroupId')::uuid) IS NOT TRUE
	`, budgetID, channel, merchant).Scan(&match.PayeeName, &match.CategoryID, &match.CategoryName, &match.Source)
	if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, repository.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &match, nil
}
