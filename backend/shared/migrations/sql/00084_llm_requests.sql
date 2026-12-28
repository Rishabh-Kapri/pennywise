-- +goose Up
-- What a message step sent to a model, after the privacy filter, so the Jobs
-- page can show it beside the original. Only bank messages: the chat,
-- statements, bills and receipts are never kept here. The original stays in the
-- job's payload.
CREATE TABLE llm_requests (
    usage_id UUID PRIMARY KEY REFERENCES llm_usage(id) ON DELETE CASCADE,
    -- The model's privacy mode for the step: redacted, exact, no_amounts, ...
    filter TEXT NOT NULL,
    -- [{"role": "...", "text": "..."}], in the order sent.
    parts JSONB NOT NULL CHECK (jsonb_typeof(parts) = 'array'),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE llm_requests;
