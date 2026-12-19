-- +goose Up
-- Working memory (what "remember: ..." saves) was one document per budget, so
-- an editor's note landed in the owner's system prompt and the owner's saved
-- preferences reached every member. It is now one document per member.
-- Existing documents belong to the budget's owner, who was the only member
-- when they could first be written.
ALTER TABLE working_memory ADD COLUMN user_id UUID REFERENCES auth_users(id) ON DELETE CASCADE;
UPDATE working_memory w SET user_id = b.user_id FROM budgets b WHERE b.id = w.budget_id;
DELETE FROM working_memory WHERE user_id IS NULL;
ALTER TABLE working_memory ALTER COLUMN user_id SET NOT NULL;
ALTER TABLE working_memory DROP CONSTRAINT working_memory_budget_id_key;
ALTER TABLE working_memory ADD CONSTRAINT working_memory_budget_user_key UNIQUE (budget_id, user_id);

-- +goose Down
DELETE FROM working_memory w USING budgets b WHERE b.id = w.budget_id AND w.user_id <> b.user_id;
ALTER TABLE working_memory DROP CONSTRAINT working_memory_budget_user_key;
ALTER TABLE working_memory ADD CONSTRAINT working_memory_budget_id_key UNIQUE (budget_id);
ALTER TABLE working_memory DROP COLUMN user_id;
