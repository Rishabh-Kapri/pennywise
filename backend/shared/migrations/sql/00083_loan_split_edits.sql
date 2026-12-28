-- +goose Up
-- Approval and note edits bump version but leave the payment intact.
-- SaveSplit still checks the version when a correction is submitted.
CREATE OR REPLACE VIEW linked_loan_payments WITH (security_invoker=true) AS
SELECT t.budget_id,t.id,t.version,t.account_id AS source_id,t.date,t.amount AS total,
 x.account_id,CASE WHEN x.expected=t.amount THEN x.amount ELSE 0 END AS amount,
 x.expected<>t.amount AS needs_review,x.manual
FROM transactions t
LEFT JOIN LATERAL (
 SELECT max(s.revision) AS revision FROM loan_splits s
 WHERE s.budget_id=t.budget_id AND s.payment_id=t.id AND s.source_id=t.account_id
  AND s.effective_on=t.date::date
  AND t.amount=(SELECT sum(amount) FROM loan_split_parts WHERE revision=s.revision)
) fix ON true
JOIN LATERAL (
 SELECT q.*,sum(q.amount) OVER () AS expected FROM (
  SELECT p.account_id,p.amount,true AS manual FROM loan_split_parts p WHERE p.revision=fix.revision
  UNION ALL
  SELECT g.account_id,coalesce((SELECT l.amount FROM loan_terms l WHERE l.budget_id=g.budget_id
   AND l.account_id=g.account_id AND l.effective_on<=t.date::date ORDER BY l.effective_on DESC LIMIT 1),0),false
  FROM loan_groups g WHERE fix.revision IS NULL AND g.budget_id=t.budget_id AND g.source_id=t.account_id
   AND g.effective_on<=t.date::date AND (g.ended_on IS NULL OR t.date::date<g.ended_on)
 ) q
) x ON true
WHERE NOT t.deleted AND t.status<>'REJECTED' AND t.amount>0
 AND EXISTS (SELECT FROM loan_groups g WHERE g.budget_id=t.budget_id AND g.source_id=t.account_id AND g.effective_on<=t.date::date AND (g.ended_on IS NULL OR t.date::date<g.ended_on));

-- +goose Down
CREATE OR REPLACE VIEW linked_loan_payments WITH (security_invoker=true) AS
SELECT t.budget_id,t.id,t.version,t.account_id AS source_id,t.date,t.amount AS total,
 x.account_id,CASE WHEN x.expected=t.amount THEN x.amount ELSE 0 END AS amount,
 x.expected<>t.amount AS needs_review,x.manual
FROM transactions t
LEFT JOIN LATERAL (
 SELECT max(s.revision) AS revision FROM loan_splits s
 WHERE s.budget_id=t.budget_id AND s.payment_id=t.id AND s.payment_version=t.version
) fix ON true
JOIN LATERAL (
 SELECT q.*,sum(q.amount) OVER () AS expected FROM (
  SELECT p.account_id,p.amount,true AS manual FROM loan_split_parts p WHERE p.revision=fix.revision
  UNION ALL
  SELECT g.account_id,coalesce((SELECT l.amount FROM loan_terms l WHERE l.budget_id=g.budget_id
   AND l.account_id=g.account_id AND l.effective_on<=t.date::date ORDER BY l.effective_on DESC LIMIT 1),0),false
  FROM loan_groups g WHERE fix.revision IS NULL AND g.budget_id=t.budget_id AND g.source_id=t.account_id
   AND g.effective_on<=t.date::date AND (g.ended_on IS NULL OR t.date::date<g.ended_on)
 ) q
) x ON true
WHERE NOT t.deleted AND t.status<>'REJECTED' AND t.amount>0
 AND EXISTS (SELECT FROM loan_groups g WHERE g.budget_id=t.budget_id AND g.source_id=t.account_id AND g.effective_on<=t.date::date AND (g.ended_on IS NULL OR t.date::date<g.ended_on));
