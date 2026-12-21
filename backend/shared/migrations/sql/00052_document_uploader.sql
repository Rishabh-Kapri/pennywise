-- +goose Up
-- Never assign an unknown uploader to a different member.
ALTER TABLE transaction_documents ADD COLUMN uploaded_by uuid REFERENCES auth_users(id) ON DELETE SET NULL;

-- +goose Down
ALTER TABLE transaction_documents DROP COLUMN uploaded_by;
