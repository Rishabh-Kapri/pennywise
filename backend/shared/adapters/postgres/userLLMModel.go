package postgres

import (
	"context"
	"errors"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type userLLMModelRepo struct {
	userLLMModelStore
	userLLMModelRank
}

type userLLMModelStore struct {
	BaseRepository
}

func NewUserLLMModelRepository(pool *pgxpool.Pool) repository.UserLLMModelRepository {
	base := NewBaseRepository(pool)
	models := userLLMModelStore{base}
	return &userLLMModelRepo{models, userLLMModelRank{base, models}}
}

const userLLMModelColumns = `
	m.id, m.user_id, m.provider_id, p.provider, m.kind, m.slug, COALESCE(m.endpoint, '') AS endpoint,
	m.is_default, m.enabled, m.priority, m.last_verified_at, COALESCE(m.last_error, '') AS last_error,
	m.price_per_call_micros, m.price_input_per_mtok_micros, m.price_output_per_mtok_micros,
	m.max_output_tokens, m.context_window, p.privacy || m.privacy AS privacy,
	m.created_at, m.updated_at`

func (r *userLLMModelStore) ListByUser(ctx context.Context, userID uuid.UUID) ([]model.UserLLMModel, error) {
	return queryList(ctx, r, byName[model.UserLLMModel], `
		SELECT `+userLLMModelColumns+`
		FROM user_llm_models m
		JOIN user_llm_providers p ON p.id = m.provider_id
		WHERE m.user_id = $1
		ORDER BY m.kind, m.is_default DESC, m.priority, m.created_at
	`, userID)
}

func (r *userLLMModelStore) ListUsableForBudget(
	ctx context.Context,
	budgetID uuid.UUID,
	kinds ...model.LLMModelKind,
) ([]model.UserLLMModel, error) {
	kindNames := make([]string, 0, len(kinds))
	for _, kind := range kinds {
		kindNames = append(kindNames, string(kind))
	}
	return queryList(ctx, r, byName[model.UserLLMModel], `
		SELECT `+userLLMModelColumns+`, p.api_key_encrypted,
			COALESCE(p.base_url, '') AS base_url, p.updated_at AS key_updated_at
		FROM user_llm_models m
		JOIN user_llm_providers p ON p.id = m.provider_id
		JOIN budgets b ON b.user_id = m.user_id
		WHERE b.id = $1 AND b.deleted = FALSE AND p.enabled AND m.enabled
			AND (cardinality($2::text[]) = 0 OR m.kind::text = ANY($2::text[]))
		ORDER BY m.is_default DESC, m.priority, m.created_at
	`, budgetID, kindNames)
}

func (r *userLLMModelStore) Get(ctx context.Context, userID, id uuid.UUID) (*model.UserLLMModel, error) {
	m, err := queryOne(ctx, r, byName[model.UserLLMModel], `
		SELECT `+userLLMModelColumns+`
		FROM user_llm_models m
		JOIN user_llm_providers p ON p.id = m.provider_id
		WHERE m.user_id = $1 AND m.id = $2
	`, userID, id)
	return m, orNotFound(err, repository.ErrLLMModelNotFound)
}

func (r *userLLMModelStore) Create(
	ctx context.Context,
	userID uuid.UUID,
	in repository.UserLLMModelCreate,
) (*model.UserLLMModel, error) {
	var id uuid.UUID
	err := r.InTx(ctx, func(ctx context.Context) error {
		if in.MakeDefault {
			if err := r.exec(ctx, `
				UPDATE user_llm_models SET is_default = false, updated_at = now()
				WHERE user_id = $1 AND kind = $2 AND is_default
			`, userID, in.Kind); err != nil {
				return err
			}
		}
		// The key must be the user's own; the first model of a kind becomes
		// its default.
		var err error
		id, err = queryValue[uuid.UUID](ctx, r, `
			INSERT INTO user_llm_models (user_id, provider_id, kind, slug, endpoint, is_default, last_verified_at, priority,
				price_per_call_micros, price_input_per_mtok_micros, price_output_per_mtok_micros)
			SELECT $1, p.id, $3, $4, NULLIF($5, ''),
				$6 OR NOT EXISTS (
					SELECT 1 FROM user_llm_models d WHERE d.user_id = $1 AND d.kind = $3 AND d.is_default
				),
				CASE WHEN $7 THEN now() END,
				(SELECT COALESCE(MAX(o.priority) + 1, 0) FROM user_llm_models o WHERE o.user_id = $1 AND o.kind = $3),
				$8, $9, $10
			FROM user_llm_providers p
			WHERE p.user_id = $1 AND p.provider = $2
			RETURNING id
		`, userID, in.Provider, in.Kind, in.Slug, in.Endpoint, in.MakeDefault, in.VerifiedAt,
			in.Pricing.PricePerCallMicros, in.Pricing.PriceInputPerMTokMicros, in.Pricing.PriceOutputPerMTokMicros)
		return mapModelUniqueViolation(orNotFound(err, repository.ErrLLMProviderNotFound))
	})
	if err != nil {
		return nil, err
	}
	return r.Get(ctx, userID, id)
}

func (r *userLLMModelStore) Update(
	ctx context.Context,
	userID, id uuid.UUID,
	slug, endpoint string,
) (*model.UserLLMModel, error) {
	err := r.updateOne(ctx, userID, id,
		`slug = $3, endpoint = NULLIF($4, ''), last_verified_at = now(), last_error = NULL`, slug, endpoint)
	if err != nil {
		return nil, mapModelUniqueViolation(err)
	}
	return r.Get(ctx, userID, id)
}

// updateOne applies set to the user's model; set may use $3 onward.
func (r *userLLMModelStore) updateOne(ctx context.Context, userID, id uuid.UUID, set string, args ...any) error {
	return r.execOne(ctx, repository.ErrLLMModelNotFound,
		`UPDATE user_llm_models SET `+set+`, updated_at = now() WHERE user_id = $1 AND id = $2`,
		append([]any{userID, id}, args...)...)
}

func (r *userLLMModelStore) SetPrivacy(
	ctx context.Context,
	userID, id uuid.UUID,
	privacy model.LLMPrivacy,
) (*model.UserLLMModel, error) {
	if err := r.updateOne(ctx, userID, id, `privacy = COALESCE((
		SELECT jsonb_object_agg(own.task, own.rule) FROM jsonb_each($3::jsonb) own(task, rule), user_llm_providers p
		WHERE p.id = provider_id AND p.privacy -> own.task IS DISTINCT FROM own.rule), '{}')`, privacy); err != nil {
		return nil, err
	}
	return r.Get(ctx, userID, id)
}

func (r *userLLMModelStore) SetLimits(
	ctx context.Context,
	userID, id uuid.UUID,
	limits model.LLMModelLimits,
) (*model.UserLLMModel, error) {
	if err := r.updateOne(ctx, userID, id, `max_output_tokens = $3, context_window = $4`,
		limits.MaxOutputTokens, limits.ContextWindow); err != nil {
		return nil, err
	}
	return r.Get(ctx, userID, id)
}

func (r *userLLMModelStore) SetPricing(
	ctx context.Context,
	userID, id uuid.UUID,
	pricing model.LLMModelPricing,
) (*model.UserLLMModel, error) {
	err := r.InTx(ctx, func(ctx context.Context) error {
		if err := r.updateOne(ctx, userID, id, `
			price_per_call_micros = $3, price_input_per_mtok_micros = $4, price_output_per_mtok_micros = $5`,
			pricing.PricePerCallMicros, pricing.PriceInputPerMTokMicros, pricing.PriceOutputPerMTokMicros,
		); err != nil {
			return err
		}
		// Only costs the provider didn't report: theirs stay as they are.
		if err := r.exec(ctx, `
			UPDATE llm_usage u
			SET cost_micros = llm_call_cost_micros(u.status, u.input_tokens, u.output_tokens,
					m.price_per_call_micros, m.price_input_per_mtok_micros, m.price_output_per_mtok_micros),
				cost_estimated = llm_call_cost_micros(u.status, u.input_tokens, u.output_tokens,
					m.price_per_call_micros, m.price_input_per_mtok_micros, m.price_output_per_mtok_micros) IS NOT NULL
			FROM user_llm_models m
			WHERE m.id = $1 AND u.model_id = m.id AND (u.cost_micros IS NULL OR u.cost_estimated)
		`, id); err != nil {
			return err
		}
		// Agent runs keep a copy of their calls' cost; same rule as the run's
		// own rollup (a chat run counts only its turns).
		return r.exec(ctx, `
			UPDATE agent_runs ar
			SET cost_micros = (
				SELECT sum(u.cost_micros) FROM llm_usage u
				WHERE u.agent_run_id = ar.id AND (u.purpose = 'agent_turn' OR ar.agent_key <> 'chat'::agent_key)
			)
			WHERE ar.id IN (SELECT DISTINCT agent_run_id FROM llm_usage WHERE model_id = $1 AND agent_run_id IS NOT NULL)
		`, id)
	})
	if err != nil {
		return nil, err
	}
	return r.Get(ctx, userID, id)
}

func (r *userLLMModelStore) RecordVerification(ctx context.Context, budgetID, id uuid.UUID, testErr string) error {
	return r.exec(ctx, `
		UPDATE user_llm_models m
		SET last_verified_at = CASE WHEN $3 = '' THEN now() ELSE m.last_verified_at END,
		    last_error = NULLIF($3, '')
		FROM budgets b
		WHERE b.id = $1 AND b.user_id = m.user_id AND m.id = $2
	`, budgetID, id, testErr)
}

func mapModelUniqueViolation(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName != "idx_user_llm_models_default" {
		return repository.ErrLLMModelExists
	}
	return err
}
