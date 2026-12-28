package postgres

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
)

// userLLMModelRank decides which model of a kind runs, and in what order.
type userLLMModelRank struct {
	BaseRepository
	models userLLMModelStore
}

func (r *userLLMModelRank) SetDefault(ctx context.Context, userID, id uuid.UUID) (*model.UserLLMModel, error) {
	err := r.InTx(ctx, func(ctx context.Context) error {
		// Clear the old default first: the partial unique index allows one.
		if err := r.exec(ctx, `
			UPDATE user_llm_models SET is_default = false, updated_at = now()
			WHERE user_id = $1 AND is_default AND id <> $2
				AND kind = (SELECT kind FROM user_llm_models WHERE user_id = $1 AND id = $2)
		`, userID, id); err != nil {
			return err
		}
		return r.models.updateOne(ctx, userID, id, `is_default = true`)
	})
	if err != nil {
		return nil, err
	}
	return r.models.Get(ctx, userID, id)
}

func (r *userLLMModelRank) SetEnabled(
	ctx context.Context,
	userID, id uuid.UUID,
	enabled bool,
) (*model.UserLLMModel, error) {
	if err := r.models.updateOne(ctx, userID, id, `enabled = $3`, enabled); err != nil {
		return nil, err
	}
	return r.models.Get(ctx, userID, id)
}

func (r *userLLMModelRank) Reorder(
	ctx context.Context,
	userID uuid.UUID,
	kind model.LLMModelKind,
	ids []uuid.UUID,
) error {
	return r.InTx(ctx, func(ctx context.Context) error {
		total, err := queryValue[int](ctx, r,
			`SELECT count(*) FROM user_llm_models WHERE user_id = $1 AND kind = $2`, userID, kind)
		if err != nil {
			return err
		}
		tag, err := r.Executor(ctx).Exec(ctx, `
			UPDATE user_llm_models m
			SET priority = ordered.position - 1, updated_at = now()
			FROM unnest($3::uuid[]) WITH ORDINALITY AS ordered(id, position)
			WHERE m.id = ordered.id AND m.user_id = $1 AND m.kind = $2
		`, userID, kind, ids)
		if err != nil {
			return err
		}
		// Returning an error rolls the update back.
		if int(tag.RowsAffected()) != total || len(ids) != total {
			return repository.ErrLLMModelNotFound
		}
		return nil
	})
}

func (r *userLLMModelRank) Delete(ctx context.Context, userID, id uuid.UUID) error {
	return r.InTx(ctx, func(ctx context.Context) error {
		err := r.execOne(ctx, repository.ErrLLMModelNotFound,
			`DELETE FROM user_llm_models WHERE user_id = $1 AND id = $2`, userID, id)
		if err != nil {
			return err
		}
		return promoteDefaults(ctx, r, userID)
	})
}

// promoteDefaults gives every kind that has models but no default its first
// model by priority as the default, preferring enabled ones. Run after deleting models.
func promoteDefaults(ctx context.Context, r executor, userID uuid.UUID) error {
	return r.exec(ctx, `
		UPDATE user_llm_models m SET is_default = true, updated_at = now()
		FROM (
			SELECT DISTINCT ON (kind) id
			FROM user_llm_models
			WHERE user_id = $1
			ORDER BY kind, NOT enabled, priority, created_at
		) oldest
		WHERE m.id = oldest.id
			AND NOT EXISTS (
				SELECT 1 FROM user_llm_models d WHERE d.user_id = $1 AND d.kind = m.kind AND d.is_default
			)
	`, userID)
}
