-- +goose Up
-- Every loan has one dated history of rate and EMI, starting with loan_metadata
-- on the loan's first day. A link only says which loans share one payment.
ALTER TABLE loan_metadata ADD COLUMN first_payment_date text, ADD COLUMN payments_from text;
ALTER TABLE loan_splits ADD COLUMN kind text NOT NULL DEFAULT 'terms' CHECK (kind IN ('terms','link','removed'));

CREATE TABLE loan_balance_checks (
 account_id uuid REFERENCES loan_metadata(account_id) ON DELETE CASCADE,
 as_of date,
 outstanding numeric(14,2) NOT NULL CHECK (outstanding>=0),
 PRIMARY KEY (account_id,as_of)
);

-- The first day's terms now live only in loan_metadata.
UPDATE loan_metadata lm SET interest_rate=t.rate,monthly_payment=t.amount,updated_at=now()
FROM loan_terms t WHERE t.account_id=lm.account_id AND t.effective_on::text=lm.loan_start_date;

DROP VIEW loan_postings;
DROP VIEW linked_loan_payments;
DROP VIEW loan_terms;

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
 ORDER BY s.budget_id,p.account_id,s.effective_on,s.revision DESC
)
SELECT budget_id,account_id,effective_on,rate,amount,true AS base FROM start WHERE effective_on IS NOT NULL
UNION ALL
SELECT l.budget_id,l.account_id,l.effective_on,l.rate,l.amount,false
FROM latest l JOIN start USING(budget_id,account_id)
WHERE l.kind='terms' AND l.effective_on>coalesce(start.effective_on,'-infinity');

-- Resolve on read so imports, corrections, rejection and undo need no second write.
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
SELECT t.budget_id,t.account_id,t.date,t.amount FROM transactions t
JOIN loan_metadata lm ON lm.account_id=t.account_id AND NOT lm.deleted
WHERE NOT t.deleted AND t.status<>'REJECTED' AND
 (t.amount<=0 OR NOT EXISTS (SELECT FROM loan_groups g WHERE g.budget_id=t.budget_id
 AND g.source_id=t.account_id AND g.effective_on<=t.date::date))
UNION ALL SELECT budget_id,account_id,date,amount FROM linked_loan_payments;

-- +goose Down
-- Links and removals have no equivalent in the older schema.
DROP VIEW loan_postings;
DROP VIEW linked_loan_payments;
DROP VIEW loan_terms;
DROP VIEW loan_groups;
DROP TABLE loan_balance_checks;
DELETE FROM loan_splits s WHERE s.payment_id IS NULL AND (s.kind<>'terms' OR (SELECT count(*) FROM loan_split_parts p WHERE p.revision=s.revision)=1);
ALTER TABLE loan_splits DROP COLUMN kind;
ALTER TABLE loan_metadata DROP COLUMN first_payment_date, DROP COLUMN payments_from;
CREATE VIEW loan_terms WITH (security_invoker=true) AS
SELECT DISTINCT ON (s.budget_id,p.account_id,s.effective_on)
 s.budget_id,s.source_id,s.effective_on,s.revision,p.account_id,p.rate,p.amount
FROM loan_splits s JOIN loan_split_parts p USING(revision)
WHERE s.payment_id IS NULL
ORDER BY s.budget_id,p.account_id,s.effective_on,s.revision DESC;

-- Resolve on read so imports, corrections, rejection and undo need no second write.
CREATE VIEW linked_loan_payments WITH (security_invoker=true) AS
SELECT t.budget_id,t.id,t.version,t.account_id AS source_id,t.date,t.amount AS total,
 p.account_id, CASE WHEN split.expected=t.amount THEN p.amount ELSE 0 END AS amount,
 split.expected<>t.amount AS needs_review, split.payment_id IS NOT NULL AS manual
FROM transactions t
JOIN LATERAL (
 SELECT s.revision,s.payment_id,(SELECT sum(amount) FROM loan_split_parts WHERE revision=s.revision) AS expected
 FROM loan_splits s WHERE s.budget_id=t.budget_id AND s.source_id=t.account_id
 AND s.effective_on<=t.date::date AND (s.payment_id IS NULL OR (s.payment_id=t.id AND s.payment_version=t.version))
 ORDER BY (s.payment_id IS NOT NULL) DESC,s.effective_on DESC,s.revision DESC LIMIT 1
) split ON true
JOIN loan_split_parts p ON p.revision=split.revision
WHERE NOT t.deleted AND t.status<>'REJECTED' AND t.amount>0;

CREATE VIEW loan_postings WITH (security_invoker=true) AS
SELECT t.budget_id,t.account_id,t.date,t.amount FROM transactions t
JOIN loan_metadata lm ON lm.account_id=t.account_id AND NOT lm.deleted
WHERE NOT t.deleted AND t.status<>'REJECTED' AND
 (t.amount<=0 OR NOT EXISTS (SELECT FROM loan_splits s WHERE s.budget_id=t.budget_id
 AND s.source_id=t.account_id AND s.payment_id IS NULL AND s.effective_on<=t.date::date))
UNION ALL SELECT budget_id,account_id,date,amount FROM linked_loan_payments;
