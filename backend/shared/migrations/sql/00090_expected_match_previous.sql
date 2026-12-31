-- +goose Up
-- The category a credit had before a match moved it to the purchase's, and the
-- version that move left it at: {categoryId, parts, version}. Undo puts it back
-- while nobody has changed the credit since. NULL when the match moved nothing.
ALTER TABLE expected_payment_matches ADD COLUMN previous jsonb;

-- +goose Down
ALTER TABLE expected_payment_matches DROP COLUMN previous;
