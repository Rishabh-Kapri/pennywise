-- +goose Up
-- YYYY-MM sorts chronologically. Compute the budget's last month across
-- category ranges once instead of scanning all flows once per category.
CREATE OR REPLACE VIEW category_balances_by_month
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
    SELECT budget_id, category_id, MIN(month) AS first_month,
           MAX(MAX(month)) OVER (PARTITION BY budget_id) AS last_month
    FROM category_flows
    GROUP BY budget_id, category_id
) r
JOIN categories c ON c.id = r.category_id AND c.budget_id = r.budget_id AND c.deleted = FALSE
CROSS JOIN LATERAL generate_series(
    to_date(r.first_month, 'YYYY-MM'),
    GREATEST(
        to_date(r.last_month, 'YYYY-MM'),
        date_trunc('month', now())::date
    ),
    interval '1 month'
) AS m(month)
LEFT JOIN (
    SELECT budget_id, category_id, month, SUM(budgeted) AS budgeted, SUM(activity) AS activity
    FROM category_flows
    GROUP BY budget_id, category_id, month
) f ON f.budget_id = r.budget_id AND f.category_id = r.category_id AND f.month = to_char(m.month, 'YYYY-MM');

-- +goose Down
CREATE OR REPLACE VIEW category_balances_by_month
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
