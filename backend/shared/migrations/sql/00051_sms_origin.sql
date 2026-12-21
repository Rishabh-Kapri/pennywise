-- +goose Up
-- Unattributed historical messages stay private.
ALTER TABLE inbound_messages ADD COLUMN sms_origin jsonb;
ALTER TABLE transaction_sources ADD COLUMN sms_origin jsonb;

-- +goose Down
ALTER TABLE transaction_sources DROP COLUMN sms_origin;
ALTER TABLE inbound_messages DROP COLUMN sms_origin;
