-- +goose Up
-- Token limits the owner sets on a model. NULL is the default: replies in the
-- chat have no limit, and Ollama gets Pennywise's own context size.
ALTER TABLE user_llm_models
    ADD COLUMN max_output_tokens INTEGER CHECK (max_output_tokens > 0),
    ADD COLUMN context_window INTEGER CHECK (context_window > 0);

-- What every model on a key may be sent, by task, in the shape of
-- user_llm_models.privacy. A model's own rule for a task wins.
ALTER TABLE user_llm_providers
    ADD COLUMN privacy JSONB NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(privacy) = 'object');

-- +goose Down
-- Models keep the privacy they really had.
UPDATE user_llm_models m SET privacy = p.privacy || m.privacy
FROM user_llm_providers p WHERE p.id = m.provider_id AND p.privacy <> '{}';
ALTER TABLE user_llm_providers DROP COLUMN privacy;
ALTER TABLE user_llm_models DROP COLUMN context_window, DROP COLUMN max_output_tokens;
