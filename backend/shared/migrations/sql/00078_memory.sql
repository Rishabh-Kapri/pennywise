-- +goose Up
-- The agent's long-term memory. Design: docs/memory.md. Its facts are the rows
-- other tables already hold; these are the layers built on them.
-- No GRANT to pennywise_agent_ro: memory is read through cipher's service, which
-- knows whose it is.
--
-- Vectors compare only within one embedding model, so each row names its own.
-- They are NULL until a model has answered. There is no HNSW index on purpose:
-- it would search every budget first and drop most hits, and one budget's rows
-- are few enough to compare exactly.

-- One real event, such as an order, and the facts that belong to it.
CREATE TABLE memory_episodes (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 budget_id uuid NOT NULL REFERENCES budgets(id) ON DELETE CASCADE,
 -- Whose activity it is. Only they may see it: it can name what they bought.
 user_id uuid NOT NULL REFERENCES auth_users(id) ON DELETE CASCADE,
 kind text NOT NULL CHECK (kind<>''),
 -- What it was made from, so the same event is never remembered twice.
 key text NOT NULL CHECK (key<>''),
 summary text NOT NULL CHECK (summary<>''),
 -- The day of the event itself, not of when it was saved (created_at).
 happened_on date NOT NULL,
 -- Where that day comes from. A payment can be dated later than the purchase.
 dated_by text NOT NULL CHECK (dated_by IN ('receipt','payment')),
 -- The rows it is made from: [{"kind":"transaction","id":"…"}]. Whoever deletes
 -- one must tell the memory service.
 facts jsonb NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(facts)='array'),
 embedding vector(1024),
 embedding_model text,
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE (budget_id,key),
 CHECK ((embedding IS NULL)=(embedding_model IS NULL))
);
CREATE INDEX memory_episodes_when ON memory_episodes(budget_id,user_id,happened_on);
CREATE INDEX memory_episodes_facts ON memory_episodes USING gin(facts jsonb_path_ops);

-- What a person did with a suggestion, or told the agent. Append-only: an answer
-- that no longer counts is retired.
CREATE TABLE memory_feedback (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 budget_id uuid NOT NULL REFERENCES budgets(id) ON DELETE CASCADE,
 user_id uuid NOT NULL REFERENCES auth_users(id) ON DELETE CASCADE,
 episode_id uuid REFERENCES memory_episodes(id) ON DELETE CASCADE,
 -- The payment a merchant answer is about.
 transaction_id uuid REFERENCES transactions(id) ON DELETE CASCADE,
 -- category: a kind of thing belongs in a category. merchant: a merchant, as the
 -- bank names it, is this payee and belongs in this category. meaning: how this
 -- budget uses a word or a payee. preference: how one person likes to be answered.
 kind text NOT NULL CHECK (kind IN ('category','merchant','meaning','preference')),
 verdict text NOT NULL CHECK (verdict IN ('accepted','corrected','stated')),
 -- What the person said about next time. NULL: they weren't asked, or didn't say.
 applies text CHECK (applies IN ('always','once','depends')),
 -- The thing in plain words ("laundry basket"), what was said, or the merchant.
 subject text NOT NULL CHECK (subject<>''),
 -- subject without case, spacing and plural, to tell the same thing again.
 -- For a merchant it is transaction_sources.lookup_key: "CARD | AMAZON".
 subject_key text NOT NULL CHECK (subject_key<>''),
 suggested_payee_id uuid REFERENCES payees(id) ON DELETE SET NULL,
 payee_id uuid REFERENCES payees(id) ON DELETE CASCADE,
 suggested_category_id uuid REFERENCES categories(id) ON DELETE SET NULL,
 category_id uuid REFERENCES categories(id) ON DELETE CASCADE,
 embedding vector(1024),
 embedding_model text,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 retired_at timestamptz,
 CHECK ((kind IN ('category','merchant'))=(category_id IS NOT NULL)),
 CHECK ((kind='merchant')=(payee_id IS NOT NULL)),
 CHECK (kind='merchant' OR (applies IS NULL AND transaction_id IS NULL)),
 CHECK ((embedding IS NULL)=(embedding_model IS NULL))
);
CREATE INDEX memory_feedback_subject ON memory_feedback(budget_id,kind,subject_key) WHERE retired_at IS NULL;
CREATE INDEX memory_feedback_episode ON memory_feedback(episode_id) WHERE retired_at IS NULL;
CREATE INDEX memory_feedback_transaction ON memory_feedback(transaction_id) WHERE transaction_id IS NOT NULL;
-- One payment is one answer.
CREATE UNIQUE INDEX memory_feedback_one_per_payment ON memory_feedback(transaction_id) WHERE retired_at IS NULL;

-- What was learned: one row per conclusion, worked out again from the feedback
-- about its subject whenever that changes. Never written any other way. The
-- feedback for and against it is that with the same kind and subject_key.
CREATE TABLE memory_notes (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 budget_id uuid NOT NULL REFERENCES budgets(id) ON DELETE CASCADE,
 -- Set for a preference, which is one person's. The rest is the household's.
 private_to uuid REFERENCES auth_users(id) ON DELETE CASCADE,
 kind text NOT NULL CHECK (kind IN ('category','merchant','meaning','preference')),
 body text NOT NULL CHECK (body<>''),
 subject_key text NOT NULL CHECK (subject_key<>''),
 payee_id uuid REFERENCES payees(id) ON DELETE CASCADE,
 -- NULL for a merchant whose category depends on the payment.
 category_id uuid REFERENCES categories(id) ON DELETE CASCADE,
 embedding vector(1024),
 embedding_model text,
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now(),
 -- Kept when it stops being true, and reopened if that is undone.
 closed_at timestamptz,
 UNIQUE NULLS NOT DISTINCT (budget_id,kind,subject_key,category_id,private_to),
 CHECK (CASE kind WHEN 'category' THEN category_id IS NOT NULL WHEN 'merchant' THEN true ELSE category_id IS NULL END),
 CHECK ((kind='merchant')=(payee_id IS NOT NULL)),
 CHECK ((kind='preference')=(private_to IS NOT NULL)),
 CHECK ((embedding IS NULL)=(embedding_model IS NULL))
);

-- +goose Down
DROP TABLE memory_notes;
DROP TABLE memory_feedback;
DROP TABLE memory_episodes;
