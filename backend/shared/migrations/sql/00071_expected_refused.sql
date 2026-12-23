-- +goose Up
-- Credits the user said aren't the money they expect, so they aren't asked again.
ALTER TABLE expected_payments ADD COLUMN refused uuid[] NOT NULL DEFAULT '{}';

-- +goose Down
ALTER TABLE expected_payments DROP COLUMN refused;
