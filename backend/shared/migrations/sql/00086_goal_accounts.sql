-- +goose Up
-- A goal is a total being built up, wherever the money is. Accounts can hold
-- it as well as categories, and its amount can be typed in.
ALTER TABLE plan_goals
 ADD COLUMN description text NOT NULL DEFAULT '' CHECK (char_length(description)<=500),
 -- NULL: an emergency fund worked out from months of expenses, or a loan
 ADD COLUMN amount numeric(14,2) CHECK (amount>0);
UPDATE plan_goals g SET amount=t.total FROM (SELECT goal_id,sum(target) AS total FROM plan_goal_categories WHERE role='fund' GROUP BY goal_id) t
 WHERE g.kind='spend' AND t.goal_id=g.id AND t.total>0;
ALTER TABLE plan_goals DROP CONSTRAINT plan_goals_check,
 ADD CONSTRAINT plan_goals_check CHECK (kind<>'emergency' OR (scope IS NOT NULL AND (months IS NOT NULL OR amount IS NOT NULL)));

-- The key keeps an account to one goal, so its money can't count twice.
CREATE TABLE plan_goal_accounts (
 account_id uuid PRIMARY KEY REFERENCES accounts(id) ON DELETE CASCADE,
 goal_id uuid NOT NULL REFERENCES plan_goals(id) ON DELETE CASCADE
);
CREATE INDEX plan_goal_accounts_goal ON plan_goal_accounts(goal_id);

-- +goose Down
DROP TABLE plan_goal_accounts;
UPDATE plan_goals SET months=6 WHERE kind='emergency' AND months IS NULL;
ALTER TABLE plan_goals DROP CONSTRAINT plan_goals_check,
 ADD CONSTRAINT plan_goals_check CHECK (kind<>'emergency' OR (months IS NOT NULL AND scope IS NOT NULL)),
 DROP COLUMN amount,DROP COLUMN description;
