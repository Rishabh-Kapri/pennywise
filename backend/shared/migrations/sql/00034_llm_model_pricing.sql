-- +goose Up
-- Prices a user enters for a model whose provider reports no cost (TypeSafe,
-- Lumo, and the token counts OpenAI and Anthropic send without a price). All
-- in millionths of a US dollar; NULL means "no price". A call costs the
-- per-call price (successful calls only) plus its tokens at the per-million
-- rates.
ALTER TABLE user_llm_models
    ADD COLUMN price_per_call_micros BIGINT,
    ADD COLUMN price_input_per_mtok_micros BIGINT,
    ADD COLUMN price_output_per_mtok_micros BIGINT,
    ADD CONSTRAINT user_llm_models_prices_non_negative CHECK (
        (price_per_call_micros IS NULL OR price_per_call_micros >= 0)
        AND (price_input_per_mtok_micros IS NULL OR price_input_per_mtok_micros >= 0)
        AND (price_output_per_mtok_micros IS NULL OR price_output_per_mtok_micros >= 0)
    );

-- model_id: the saved model the call ran on, so its price can be applied now
-- and again whenever it changes. cost_estimated: cost_micros came from that
-- price, not from the provider, so a new price replaces it.
ALTER TABLE llm_usage
    ADD COLUMN model_id UUID REFERENCES user_llm_models(id) ON DELETE SET NULL,
    ADD COLUMN cost_estimated BOOLEAN NOT NULL DEFAULT false;
CREATE INDEX idx_llm_usage_model ON llm_usage (model_id) WHERE model_id IS NOT NULL;

-- The one place a price becomes a cost: used when a call is recorded and when
-- a model's price changes. NULL when the model has no price, or only token
-- prices and the call reported no tokens.
-- +goose StatementBegin
CREATE FUNCTION llm_call_cost_micros(
    status TEXT,
    input_tokens INTEGER,
    output_tokens INTEGER,
    per_call BIGINT,
    input_per_mtok BIGINT,
    output_per_mtok BIGINT
) RETURNS BIGINT
LANGUAGE sql IMMUTABLE AS $$
    SELECT CASE
        WHEN per_call IS NULL AND input_per_mtok IS NULL AND output_per_mtok IS NULL THEN NULL
        WHEN per_call IS NULL AND input_tokens IS NULL AND output_tokens IS NULL THEN NULL
        ELSE (CASE WHEN status = 'ok' THEN COALESCE(per_call, 0) ELSE 0 END)
            + round(COALESCE(input_tokens, 0)::numeric * COALESCE(input_per_mtok, 0) / 1000000)::bigint
            + round(COALESCE(output_tokens, 0)::numeric * COALESCE(output_per_mtok, 0) / 1000000)::bigint
    END
$$;
-- +goose StatementEnd

-- Link the calls made before model_id existed. A row names the provider and
-- the model that answered, which isn't always the saved slug (TypeSafe's
-- "jev-latest" answers as "typesafe/jev-1.13-..."; OpenAI's "gpt-4o" as
-- "gpt-4o-2024-08-06"), so: an exact slug first, then the longest slug the
-- answer starts with, then the only model of the call's kind on that key,
-- then the only model on that key at all.
WITH candidates AS (
    SELECT m.id, m.user_id, p.provider::text AS provider, m.kind, m.slug
    FROM user_llm_models m
    JOIN user_llm_providers p ON p.id = m.provider_id
)
UPDATE llm_usage u
SET model_id = (
    SELECT c.id FROM candidates c
    WHERE c.user_id = u.user_id AND c.provider = u.provider AND c.slug = u.model
    ORDER BY (c.kind::text = CASE u.purpose WHEN 'decision' THEN 'decision' WHEN 'embedding' THEN 'embedding' ELSE 'chat' END) DESC
    LIMIT 1
)
WHERE u.model_id IS NULL AND u.user_id IS NOT NULL;

WITH candidates AS (
    SELECT m.id, m.user_id, p.provider::text AS provider, m.slug
    FROM user_llm_models m
    JOIN user_llm_providers p ON p.id = m.provider_id
)
UPDATE llm_usage u
SET model_id = (
    SELECT c.id FROM candidates c
    WHERE c.user_id = u.user_id AND c.provider = u.provider
        AND u.model LIKE replace(replace(replace(c.slug, '\', '\\'), '%', '\%'), '_', '\_') || '-%'
    ORDER BY length(c.slug) DESC
    LIMIT 1
)
WHERE u.model_id IS NULL AND u.user_id IS NOT NULL;

UPDATE llm_usage u
SET model_id = only_one.id
FROM (
    SELECT m.user_id, p.provider::text AS provider, m.kind::text AS kind, (array_agg(m.id))[1] AS id
    FROM user_llm_models m
    JOIN user_llm_providers p ON p.id = m.provider_id
    GROUP BY 1, 2, 3
    HAVING count(*) = 1
) only_one
WHERE u.model_id IS NULL
    AND u.user_id = only_one.user_id AND u.provider = only_one.provider
    AND only_one.kind = CASE u.purpose WHEN 'decision' THEN 'decision' WHEN 'embedding' THEN 'embedding' ELSE 'chat' END;

UPDATE llm_usage u
SET model_id = only_one.id
FROM (
    SELECT m.user_id, p.provider::text AS provider, (array_agg(m.id))[1] AS id
    FROM user_llm_models m
    JOIN user_llm_providers p ON p.id = m.provider_id
    GROUP BY 1, 2
    HAVING count(*) = 1
) only_one
WHERE u.model_id IS NULL AND u.user_id = only_one.user_id AND u.provider = only_one.provider;

-- +goose Down
DROP INDEX idx_llm_usage_model;
-- Costs that came from a user's price go with the prices.
UPDATE llm_usage SET cost_micros = NULL WHERE cost_estimated;
ALTER TABLE llm_usage DROP COLUMN cost_estimated, DROP COLUMN model_id;
DROP FUNCTION llm_call_cost_micros(TEXT, INTEGER, INTEGER, BIGINT, BIGINT, BIGINT);
ALTER TABLE user_llm_models
    DROP CONSTRAINT user_llm_models_prices_non_negative,
    DROP COLUMN price_per_call_micros,
    DROP COLUMN price_input_per_mtok_micros,
    DROP COLUMN price_output_per_mtok_micros;
