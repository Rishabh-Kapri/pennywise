-- +goose Up
-- Tag names are unique per budget ignoring case and surrounding spaces, so
-- "Travel" and " travel" can't both exist. Existing look-alikes are merged
-- into the oldest one: transactions move to it and the rest are deleted.
-- +goose StatementBegin
WITH ranked AS (
    SELECT id,
           first_value(id) OVER (PARTITION BY budget_id, lower(btrim(name)) ORDER BY created_at, id) AS keep
    FROM tags
    WHERE deleted = FALSE
), dupes AS (
    SELECT id, keep FROM ranked WHERE id <> keep
), moved AS (
    UPDATE transactions t
    SET tag_ids = ARRAY(
            SELECT DISTINCT COALESCE(d.keep, x.id)
            FROM unnest(t.tag_ids) AS x(id)
            LEFT JOIN dupes d ON d.id = x.id
        ),
        updated_at = NOW(),
        version = version + 1
    WHERE t.tag_ids && ARRAY(SELECT id FROM dupes)
)
UPDATE tags SET deleted = TRUE, updated_at = NOW()
WHERE id IN (SELECT id FROM dupes);
-- +goose StatementEnd
UPDATE tags SET name = btrim(name), updated_at = NOW() WHERE deleted = FALSE AND name <> btrim(name);
DROP INDEX uniq_tags_budget_name_active;
CREATE UNIQUE INDEX uniq_tags_budget_name_active ON tags (budget_id, lower(btrim(name))) WHERE deleted = FALSE;

-- One live transfer payee per account. Only account creation makes them; this
-- keeps a second one from appearing another way. Fails if one already exists
-- twice, which would need a person to merge them.
CREATE UNIQUE INDEX uniq_payees_transfer_account ON payees (transfer_account_id)
    WHERE transfer_account_id IS NOT NULL AND deleted = FALSE;

-- +goose Down
DROP INDEX uniq_payees_transfer_account;
DROP INDEX uniq_tags_budget_name_active;
CREATE UNIQUE INDEX uniq_tags_budget_name_active ON tags (budget_id, name) WHERE deleted = false;
