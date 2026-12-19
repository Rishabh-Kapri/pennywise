-- +goose Up
-- The day of the month a monthly or yearly rule is meant to fire on. Each date
-- used to be the previous one plus a month, clamped to the month's length, so
-- a rule on the 31st slid to the 28th after February and stayed there. Now
-- every date is clamped from this day instead: 31, 28, 31, 30, 31.
-- Existing rules take the day of their next date; one that already slid can
-- be put back by editing its date.
ALTER TABLE recurring_transactions ADD COLUMN anchor_day SMALLINT
    CHECK (anchor_day BETWEEN 1 AND 31);
UPDATE recurring_transactions SET anchor_day = EXTRACT(DAY FROM next_date::date);
ALTER TABLE recurring_transactions ALTER COLUMN anchor_day SET NOT NULL;

-- +goose Down
ALTER TABLE recurring_transactions DROP COLUMN anchor_day;
