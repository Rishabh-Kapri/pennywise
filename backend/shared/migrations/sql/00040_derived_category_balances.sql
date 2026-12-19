-- +goose Up
-- Category balances are worked out from the rows that already exist instead of
-- being kept as a stored running total. Every write path had to remember to
-- patch monthly_budgets.carryover_balance, and some didn't (deleting or editing
-- the tracking side of a transfer, two deletes at once), so the stored totals
-- drifted. Now a balance is: everything assigned to the category plus
-- everything spent from it, up to that month.

-- Two requests could both see "no row yet" for a month and both insert one.
-- Keep the row written last (an update wrote the same amount to every copy)
-- and make it impossible from here on.
DELETE FROM monthly_budgets mb
USING (
    SELECT id, row_number() OVER (
        PARTITION BY budget_id, category_id, month ORDER BY updated_at DESC, id
    ) AS n
    FROM monthly_budgets
) d
WHERE mb.id = d.id AND d.n > 1;

DROP VIEW category_balances_by_month;
DROP INDEX idx_monthly_budgets_lookup;
CREATE UNIQUE INDEX uniq_monthly_budgets_month ON monthly_budgets (budget_id, category_id, month);
ALTER TABLE monthly_budgets DROP COLUMN carryover_balance;
-- Only new rows are checked; the views below skip any old malformed month.
ALTER TABLE monthly_budgets ADD CONSTRAINT monthly_budgets_month_format
    CHECK (month ~ '^[0-9]{4}-(0[1-9]|1[0-2])$') NOT VALID;

-- A transaction or a budgeted amount can only use a category of its own
-- budget. NOT VALID: existing rows aren't checked, new ones are.
ALTER TABLE categories ADD CONSTRAINT categories_id_budget_key UNIQUE (id, budget_id);
ALTER TABLE transactions ADD CONSTRAINT transactions_category_same_budget
    FOREIGN KEY (category_id, budget_id) REFERENCES categories (id, budget_id) NOT VALID;
ALTER TABLE monthly_budgets ADD CONSTRAINT monthly_budgets_category_same_budget
    FOREIGN KEY (category_id, budget_id) REFERENCES categories (id, budget_id) NOT VALID;

-- One inflow category per budget: the one budgets.metadata names. Clients
-- could set is_system on any category before; those flags are cleared.
UPDATE categories c SET is_system = FALSE, updated_at = NOW()
FROM budgets b
WHERE c.budget_id = b.id AND c.is_system
  AND c.id IS DISTINCT FROM (b.metadata ->> 'inflowCategoryId')::uuid;
CREATE UNIQUE INDEX uniq_categories_system_per_budget ON categories (budget_id)
    WHERE is_system AND NOT deleted;

-- category_flows: every amount that moves money in or out of a category, one
-- row each. This is the single rule for what counts:
--
--   * Assigning X to a category adds X to it and takes X from Ready to Assign
--     (the budget's inflow category, budgets.metadata.inflowCategoryId).
--   * A transaction on a budget account (checking, savings, creditCard) counts
--     in its category. With no category, or the inflow category, or a deleted
--     category, it counts in Ready to Assign. Transfers between two budget
--     accounts have no category, so their two halves cancel out there.
--   * Transactions on tracking accounts don't touch the budget, whatever
--     category they carry. Deleted and REJECTED transactions count nowhere.
--
-- So for every month: the sum of available_balance over all of a budget's
-- categories (Ready to Assign included) is the total of its budget accounts.
CREATE VIEW category_flows
WITH (security_invoker = true) AS
SELECT mb.budget_id, mb.category_id, mb.month, mb.budgeted, 0::numeric AS activity
FROM monthly_budgets mb
JOIN budgets b ON b.id = mb.budget_id
JOIN categories c ON c.id = mb.category_id AND c.budget_id = mb.budget_id AND c.deleted = FALSE
WHERE mb.category_id IS DISTINCT FROM (b.metadata ->> 'inflowCategoryId')::uuid
  AND mb.month ~ '^[0-9]{4}-(0[1-9]|1[0-2])$'
UNION ALL
SELECT mb.budget_id, (b.metadata ->> 'inflowCategoryId')::uuid, mb.month, -mb.budgeted, 0::numeric
FROM monthly_budgets mb
JOIN budgets b ON b.id = mb.budget_id
JOIN categories c ON c.id = mb.category_id AND c.budget_id = mb.budget_id AND c.deleted = FALSE
WHERE mb.category_id IS DISTINCT FROM (b.metadata ->> 'inflowCategoryId')::uuid
  AND mb.month ~ '^[0-9]{4}-(0[1-9]|1[0-2])$'
UNION ALL
SELECT t.budget_id,
       COALESCE(c.id, (b.metadata ->> 'inflowCategoryId')::uuid),
       to_char(t.date::date, 'YYYY-MM'),
       0::numeric,
       t.amount
FROM transactions t
JOIN budgets b ON b.id = t.budget_id
JOIN accounts a ON a.id = t.account_id AND a.budget_id = t.budget_id AND a.deleted = FALSE
LEFT JOIN categories c ON c.id = t.category_id AND c.budget_id = t.budget_id AND c.deleted = FALSE
    AND c.id IS DISTINCT FROM (b.metadata ->> 'inflowCategoryId')::uuid
WHERE t.deleted = FALSE
  AND t.status <> 'REJECTED'
  AND a.type IN ('checking', 'savings', 'creditCard');

-- Per category and month: budgeted, activity, and available_balance, the
-- running total of both up to that month. A category gets a row for every
-- month from its first flow until the budget's last month (or this month, if
-- later), so the rows of one month can be summed across categories. The inflow
-- category's row is Ready to Assign as of that month: its budgeted is minus
-- everything assigned that month.
--
-- Views, not CTEs, so a filter on budget_id or category_id reaches the tables.
-- security_invoker keeps the row-level security of 00009 in force.
CREATE VIEW category_balances_by_month
WITH (security_invoker = true) AS
SELECT
    c.id                                    AS category_id,
    c.name                                  AS category_name,
    c.budget_id,
    c.hidden,
    c.is_system,
    to_char(m.month, 'YYYY-MM')             AS month,
    SUM(COALESCE(f.budgeted, 0) + COALESCE(f.activity, 0))
        OVER (PARTITION BY c.budget_id, c.id ORDER BY m.month) AS available_balance,
    COALESCE(f.budgeted, 0)                 AS budgeted,
    COALESCE(f.activity, 0)                 AS monthly_activity
FROM (
    SELECT budget_id, category_id, MIN(month) AS first_month
    FROM category_flows
    GROUP BY budget_id, category_id
) r
JOIN categories c ON c.id = r.category_id AND c.budget_id = r.budget_id AND c.deleted = FALSE
CROSS JOIN LATERAL generate_series(
    to_date(r.first_month, 'YYYY-MM'),
    GREATEST(
        (SELECT MAX(to_date(f2.month, 'YYYY-MM')) FROM category_flows f2 WHERE f2.budget_id = r.budget_id),
        date_trunc('month', now())::date
    ),
    interval '1 month'
) AS m(month)
LEFT JOIN (
    SELECT budget_id, category_id, month, SUM(budgeted) AS budgeted, SUM(activity) AS activity
    FROM category_flows
    GROUP BY budget_id, category_id, month
) f ON f.budget_id = r.budget_id AND f.category_id = r.category_id AND f.month = to_char(m.month, 'YYYY-MM');

-- The agent's read-only role reads the view; it needs the view underneath too.
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'pennywise_agent_ro') THEN
        GRANT SELECT ON category_flows TO pennywise_agent_ro;
        GRANT SELECT ON category_balances_by_month TO pennywise_agent_ro;
    END IF;
END
$$;
-- +goose StatementEnd

-- +goose Down
DROP VIEW category_balances_by_month;
DROP VIEW category_flows;
DROP INDEX uniq_categories_system_per_budget;
ALTER TABLE monthly_budgets DROP CONSTRAINT monthly_budgets_category_same_budget;
ALTER TABLE transactions DROP CONSTRAINT transactions_category_same_budget;
ALTER TABLE categories DROP CONSTRAINT categories_id_budget_key;
ALTER TABLE monthly_budgets DROP CONSTRAINT monthly_budgets_month_format;
-- Rebuilt from the old rule (every live transaction in the category, inflow
-- excluded), so the old code reads sensible numbers again.
ALTER TABLE monthly_budgets ADD COLUMN carryover_balance NUMERIC(12, 2) NOT NULL DEFAULT 0;
UPDATE monthly_budgets mb SET carryover_balance = (
    SELECT COALESCE(SUM(mb2.budgeted), 0) FROM monthly_budgets mb2
    WHERE mb2.budget_id = mb.budget_id AND mb2.category_id = mb.category_id AND mb2.month <= mb.month
) + (
    SELECT COALESCE(SUM(t.amount), 0) FROM transactions t
    WHERE t.budget_id = mb.budget_id AND t.category_id = mb.category_id AND t.deleted = FALSE
      AND to_char(t.date::date, 'YYYY-MM') <= mb.month
);
ALTER TABLE monthly_budgets ALTER COLUMN carryover_balance DROP DEFAULT;
DROP INDEX uniq_monthly_budgets_month;
CREATE INDEX idx_monthly_budgets_lookup ON monthly_budgets (budget_id, category_id, month);
CREATE VIEW category_balances_by_month
WITH (security_invoker = true) AS
WITH activity AS (
    SELECT
        t.budget_id,
        t.category_id,
        to_char(t.date::date, 'YYYY-MM') AS month,
        SUM(t.amount) AS activity
    FROM transactions t
    WHERE t.deleted = FALSE
      AND t.category_id IS NOT NULL
      AND t.transfer_account_id IS NULL
    GROUP BY t.budget_id, t.category_id, to_char(t.date::date, 'YYYY-MM')
),
keys AS (
    SELECT budget_id, category_id, month FROM monthly_budgets
    UNION
    SELECT budget_id, category_id, month FROM activity
)
SELECT
    c.id                        AS category_id,
    c.name                      AS category_name,
    c.budget_id,
    c.hidden,
    c.is_system,
    k.month,
    mb.carryover_balance        AS available_balance,
    COALESCE(mb.budgeted, 0)    AS budgeted,
    COALESCE(a.activity, 0)     AS monthly_activity
FROM keys k
JOIN categories c
    ON c.id = k.category_id
   AND c.budget_id = k.budget_id
   AND c.deleted = FALSE
LEFT JOIN monthly_budgets mb
    ON mb.category_id = k.category_id
   AND mb.budget_id = k.budget_id
   AND mb.month = k.month
LEFT JOIN activity a
    ON a.category_id = k.category_id
   AND a.budget_id = k.budget_id
   AND a.month = k.month;
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'pennywise_agent_ro') THEN
        GRANT SELECT ON category_balances_by_month TO pennywise_agent_ro;
    END IF;
END
$$;
-- +goose StatementEnd
