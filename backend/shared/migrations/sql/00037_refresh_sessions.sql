-- +goose Up
-- One row per signed-in device. A refresh token names its row (jti) and the
-- row keeps only a SHA-256 of the token. Each refresh swaps in a new token and
-- hash, so a stolen token works once at most: presenting an old one revokes the
-- session. Logout revokes its row; logout everywhere revokes them all and bumps
-- auth_users.token_version.
CREATE TABLE refresh_sessions (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id       UUID NOT NULL REFERENCES auth_users(id) ON DELETE CASCADE,
    token_hash    TEXT NOT NULL,
    -- The hash just replaced, still accepted for a few seconds so two tabs
    -- refreshing at once don't sign each other out.
    previous_hash TEXT,
    rotated_at    TIMESTAMPTZ,
    expires_at    TIMESTAMPTZ NOT NULL,
    revoked_at    TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX refresh_sessions_user_live_idx ON refresh_sessions (user_id) WHERE revoked_at IS NULL;

-- auth_users.refresh_token_hash held the raw refresh token. Nothing reads it
-- now; clear the stored tokens.
UPDATE auth_users SET refresh_token_hash = NULL WHERE refresh_token_hash IS NOT NULL;

-- +goose Down
DROP TABLE refresh_sessions;
