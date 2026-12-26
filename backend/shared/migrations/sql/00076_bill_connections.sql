-- +goose Up
-- connection tells two bills from one company apart: the account, consumer or
-- policy number printed on them. problem is why a bill waits for a person, in
-- words; only such a bill may have no amount or due date.
ALTER TABLE bills
 ALTER COLUMN due_date DROP NOT NULL,
 ADD COLUMN connection text NOT NULL DEFAULT '',
 ADD COLUMN problem text NOT NULL DEFAULT '',
 -- The message that added it, so reading that one again adds nothing.
 ADD COLUMN source_key text NOT NULL DEFAULT '',
 -- When the biller's own amount came in. Null for an estimate or one typed in.
 ADD COLUMN arrived_on date,
 ADD CONSTRAINT bills_complete CHECK (problem<>'' OR due_date IS NOT NULL AND coalesce(billed,estimate) IS NOT NULL);
CREATE UNIQUE INDEX bills_source ON bills(budget_id,source_key) WHERE source_key<>'';

-- +goose Down
DELETE FROM bills WHERE due_date IS NULL OR coalesce(billed,estimate) IS NULL;
DROP INDEX bills_source;
ALTER TABLE bills DROP CONSTRAINT bills_complete, DROP COLUMN arrived_on, DROP COLUMN source_key,
 DROP COLUMN problem, DROP COLUMN connection, ALTER COLUMN due_date SET NOT NULL;
