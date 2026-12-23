-- +goose Up
-- What a model may be sent, by task: {"assistant":{"mode":"aggregates"}}.
-- A task that isn't listed uses the default, exact amounts with identifiers
-- masked and notes left out.
ALTER TABLE user_llm_models ADD COLUMN privacy jsonb NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(privacy)='object');

-- +goose Down
ALTER TABLE user_llm_models DROP COLUMN privacy;
