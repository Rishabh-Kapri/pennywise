-- +goose Up
-- When an old job was cleared of what it held. The row stays for its
-- idempotency key, so its message is never imported twice.
ALTER TABLE jobs ADD COLUMN pruned_at TIMESTAMPTZ;

-- +goose Down
ALTER TABLE jobs DROP COLUMN pruned_at;
