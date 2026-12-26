-- +goose Up
-- An outside agent (Claude Code, Codex) that may use one budget through /api/mcp.
-- Not an api_keys row: those open the REST API, which knows nothing of the
-- privacy setting. The agent's own database role gets no access to this table.
CREATE TABLE agent_connections (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 budget_id uuid NOT NULL REFERENCES budgets(id) ON DELETE CASCADE,
 -- Who made it. It works only while they are a member of the budget.
 user_id uuid NOT NULL REFERENCES auth_users(id) ON DELETE CASCADE,
 name text NOT NULL CHECK (name<>''),
 key_hash text NOT NULL UNIQUE,
 -- The end of the key, to tell connections apart.
 key_hint text NOT NULL,
 access text NOT NULL DEFAULT 'read' CHECK (access IN ('read')),
 privacy text NOT NULL DEFAULT 'redacted' CHECK (privacy IN ('exact','redacted','totals')),
 created_at timestamptz NOT NULL DEFAULT now(),
 last_used_at timestamptz,
 -- Kept after it is revoked, so what it did can still be named.
 revoked_at timestamptz
);
CREATE INDEX agent_connections_owner ON agent_connections(budget_id,user_id) WHERE revoked_at IS NULL;

-- +goose Down
DROP TABLE agent_connections;
