-- +goose Up
-- A link can end, and a loan can be settled. Later payments belong to the loan
-- that received them; earlier splits stay.
ALTER TABLE loan_splits DROP CONSTRAINT loan_splits_kind_check,
 ADD CONSTRAINT loan_splits_kind_check CHECK (kind IN ('terms','link','removed','prepayment','unlink','settled'));
CREATE TABLE loan_settlements (
 account_id uuid PRIMARY KEY REFERENCES loan_metadata(account_id) ON DELETE CASCADE,
 budget_id uuid NOT NULL REFERENCES budgets(id) ON DELETE CASCADE,
 settled_on date NOT NULL,
 -- the lender's figures
 principal numeric(14,2) NOT NULL CHECK (principal>=0),
 interest numeric(14,2) NOT NULL DEFAULT 0 CHECK (interest>=0),
 charges numeric(14,2) NOT NULL DEFAULT 0 CHECK (charges>=0),
 reference text NOT NULL DEFAULT '',
 payment_id uuid REFERENCES transactions(id) ON DELETE SET NULL,
 -- what Pennywise had just before that day, kept to show any difference
 calculated numeric(14,2) NOT NULL,
 -- the link this settlement ended; reopening the loan brings it back
 unlink_revision bigint REFERENCES loan_splits(revision) ON DELETE SET NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX loan_settlement_budget ON loan_settlements(budget_id);
CREATE INDEX loan_settlement_payment ON loan_settlements(payment_id) WHERE payment_id IS NOT NULL;
CREATE INDEX loan_settlement_unlink ON loan_settlements(unlink_revision) WHERE unlink_revision IS NOT NULL;

DROP VIEW loan_prepaid;
DROP VIEW loan_postings;
DROP VIEW linked_loan_payments;
DROP VIEW loan_terms;
DROP VIEW loan_groups;

-- ended_on is the first day the loans no longer share a payment.
CREATE VIEW loan_groups WITH (security_invoker=true) AS
WITH steps AS (
 SELECT s.*,coalesce(count(*) FILTER (WHERE s.kind IN ('unlink','settled')) OVER (PARTITION BY s.budget_id,s.source_id
  ORDER BY s.revision ROWS BETWEEN UNBOUNDED PRECEDING AND 1 PRECEDING),0) AS period
 FROM loan_splits s WHERE s.payment_id IS NULL AND (s.kind='unlink'
  OR (s.kind='settled' AND EXISTS (SELECT FROM loan_settlements x WHERE x.unlink_revision=s.revision))
  OR (s.kind IN ('link','terms') AND EXISTS (SELECT FROM loan_split_parts o WHERE o.revision=s.revision AND o.account_id<>s.source_id)))
)
SELECT s.budget_id,s.source_id,p.account_id,min(s.effective_on) AS effective_on,e.effective_on AS ended_on
FROM steps s JOIN loan_split_parts p USING(revision)
LEFT JOIN steps e ON e.budget_id=s.budget_id AND e.source_id=s.source_id AND e.period=s.period AND e.kind IN ('unlink','settled')
WHERE s.kind NOT IN ('unlink','settled')
GROUP BY s.budget_id,s.source_id,p.account_id,s.period,e.effective_on
HAVING e.effective_on IS NULL OR min(s.effective_on)<e.effective_on;

CREATE VIEW loan_terms WITH (security_invoker=true) AS
WITH start AS (
 SELECT a.budget_id,lm.account_id,lm.interest_rate AS rate,lm.monthly_payment AS amount,
 CASE WHEN pg_input_is_valid(lm.loan_start_date,'date') THEN lm.loan_start_date::date END AS effective_on
 FROM loan_metadata lm JOIN accounts a ON a.id=lm.account_id
), latest AS (
 SELECT DISTINCT ON (s.budget_id,p.account_id,s.effective_on)
 s.budget_id,p.account_id,s.effective_on,s.kind,p.rate,p.amount
 FROM loan_splits s JOIN loan_split_parts p USING(revision)
 WHERE s.payment_id IS NULL AND s.kind IN ('terms','removed','prepayment')
 AND (s.kind<>'prepayment' OR EXISTS (SELECT FROM loan_prepayments x JOIN transactions t ON t.id=x.payment_id
  WHERE x.emi_revision=s.revision AND NOT t.deleted AND t.status<>'REJECTED'))
 ORDER BY s.budget_id,p.account_id,s.effective_on,s.revision DESC
)
SELECT budget_id,account_id,effective_on,rate,amount,true AS base FROM start WHERE effective_on IS NOT NULL
UNION ALL
SELECT l.budget_id,l.account_id,l.effective_on,l.rate,l.amount,false
FROM latest l JOIN start USING(budget_id,account_id)
WHERE l.kind<>'removed' AND l.effective_on>coalesce(start.effective_on,'-infinity');

CREATE VIEW linked_loan_payments WITH (security_invoker=true) AS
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

CREATE VIEW loan_postings WITH (security_invoker=true) AS
SELECT t.budget_id,t.account_id,t.date,t.amount,t.id FROM transactions t
JOIN loan_metadata lm ON lm.account_id=t.account_id AND NOT lm.deleted
WHERE NOT t.deleted AND t.status<>'REJECTED' AND
 (t.amount<=0 OR NOT EXISTS (SELECT FROM loan_groups g WHERE g.budget_id=t.budget_id
 AND g.source_id=t.account_id AND g.effective_on<=t.date::date AND (g.ended_on IS NULL OR t.date::date<g.ended_on)))
UNION ALL SELECT budget_id,account_id,date,amount,id FROM linked_loan_payments;

CREATE VIEW loan_prepaid WITH (security_invoker=true) AS
SELECT p.budget_id,p.account_id,p.id,p.date,least(coalesce(x.amount,p.amount),p.amount) AS amount
FROM loan_prepayments x JOIN loan_postings p ON p.id=x.payment_id AND p.account_id=x.account_id
WHERE p.amount>0;

-- +goose Down
-- Ended links have no equivalent in the older schema, so they become open again.
DROP VIEW loan_prepaid;
DROP VIEW loan_postings;
DROP VIEW linked_loan_payments;
DROP VIEW loan_terms;
DROP VIEW loan_groups;
DROP TABLE loan_settlements;
DELETE FROM loan_splits WHERE kind IN ('unlink','settled');
ALTER TABLE loan_splits DROP CONSTRAINT loan_splits_kind_check,
 ADD CONSTRAINT loan_splits_kind_check CHECK (kind IN ('terms','link','removed','prepayment'));
CREATE VIEW loan_groups WITH (security_invoker=true) AS
SELECT s.budget_id,s.source_id,p.account_id,min(s.effective_on) AS effective_on
FROM loan_splits s JOIN loan_split_parts p USING(revision)
WHERE s.payment_id IS NULL
 AND EXISTS (SELECT FROM loan_split_parts o WHERE o.revision=s.revision AND o.account_id<>s.source_id)
GROUP BY s.budget_id,s.source_id,p.account_id;
CREATE VIEW loan_terms WITH (security_invoker=true) AS
WITH start AS (
 SELECT a.budget_id,lm.account_id,lm.interest_rate AS rate,lm.monthly_payment AS amount,
 CASE WHEN pg_input_is_valid(lm.loan_start_date,'date') THEN lm.loan_start_date::date END AS effective_on
 FROM loan_metadata lm JOIN accounts a ON a.id=lm.account_id
), latest AS (
 SELECT DISTINCT ON (s.budget_id,p.account_id,s.effective_on)
 s.budget_id,p.account_id,s.effective_on,s.kind,p.rate,p.amount
 FROM loan_splits s JOIN loan_split_parts p USING(revision)
 WHERE s.payment_id IS NULL AND s.kind<>'link'
 AND (s.kind<>'prepayment' OR EXISTS (SELECT FROM loan_prepayments x JOIN transactions t ON t.id=x.payment_id
  WHERE x.emi_revision=s.revision AND NOT t.deleted AND t.status<>'REJECTED'))
 ORDER BY s.budget_id,p.account_id,s.effective_on,s.revision DESC
)
SELECT budget_id,account_id,effective_on,rate,amount,true AS base FROM start WHERE effective_on IS NOT NULL
UNION ALL
SELECT l.budget_id,l.account_id,l.effective_on,l.rate,l.amount,false
FROM latest l JOIN start USING(budget_id,account_id)
WHERE l.kind<>'removed' AND l.effective_on>coalesce(start.effective_on,'-infinity');
CREATE VIEW linked_loan_payments WITH (security_invoker=true) AS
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
 ) q
) x ON true
WHERE NOT t.deleted AND t.status<>'REJECTED' AND t.amount>0
 AND EXISTS (SELECT FROM loan_groups g WHERE g.budget_id=t.budget_id AND g.source_id=t.account_id AND g.effective_on<=t.date::date);
CREATE VIEW loan_postings WITH (security_invoker=true) AS
SELECT t.budget_id,t.account_id,t.date,t.amount,t.id FROM transactions t
JOIN loan_metadata lm ON lm.account_id=t.account_id AND NOT lm.deleted
WHERE NOT t.deleted AND t.status<>'REJECTED' AND
 (t.amount<=0 OR NOT EXISTS (SELECT FROM loan_groups g WHERE g.budget_id=t.budget_id
 AND g.source_id=t.account_id AND g.effective_on<=t.date::date))
UNION ALL SELECT budget_id,account_id,date,amount,id FROM linked_loan_payments;
CREATE VIEW loan_prepaid WITH (security_invoker=true) AS
SELECT p.budget_id,p.account_id,p.id,p.date,least(coalesce(x.amount,p.amount),p.amount) AS amount
FROM loan_prepayments x JOIN loan_postings p ON p.id=x.payment_id AND p.account_id=x.account_id
WHERE p.amount>0;
