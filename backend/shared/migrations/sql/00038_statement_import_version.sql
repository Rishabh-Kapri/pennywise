-- +goose Up
-- statement_imports.version: goes up by one whenever sections are written
-- (an edit, a re-read). Each edit loads the sections, changes them and writes
-- them back only if the version is still the one it loaded, so two edits at
-- once can't silently drop one another's change.
ALTER TABLE statement_imports ADD COLUMN version BIGINT NOT NULL DEFAULT 1;

-- +goose Down
ALTER TABLE statement_imports DROP COLUMN version;
