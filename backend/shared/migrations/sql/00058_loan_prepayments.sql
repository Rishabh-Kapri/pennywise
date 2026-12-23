-- +goose Up
-- A payment, or part of it, that went straight to principal on the day it was made.
ALTER TABLE loan_splits DROP CONSTRAINT loan_splits_kind_check,
 ADD CONSTRAINT loan_splits_kind_check CHECK (kind IN ('terms','link','removed','prepayment'));
CREATE TABLE loan_prepayments (
 payment_id uuid NOT NULL REFERENCES transactions(id) ON DELETE CASCADE,
 account_id uuid NOT NULL REFERENCES loan_metadata(account_id) ON DELETE CASCADE,
 budget_id uuid NOT NULL REFERENCES budgets(id) ON DELETE CASCADE,
 -- null means all of the loan's share, so correcting the payment needs no second edit
 amount numeric(12,2) CHECK (amount>0),
 effect text NOT NULL CHECK (effect IN ('term','emi')),
 -- the EMI this prepayment lowered; a 'prepayment' row in loan_splits
 emi_revision bigint REFERENCES loan_splits(revision) ON DELETE SET NULL,
 CHECK (effect='emi' OR emi_revision IS NULL),
 PRIMARY KEY (payment_id,account_id)
);
CREATE INDEX loan_prepayment_emi ON loan_prepayments(emi_revision) WHERE emi_revision IS NOT NULL;
CREATE INDEX loan_prepayment_account ON loan_prepayments(account_id);
CREATE INDEX loan_prepayment_budget ON loan_prepayments(budget_id);

-- A lowered EMI counts only while its prepayment stands. Removing or rejecting
-- the payment brings back whatever the history held on that date.
CREATE OR REPLACE VIEW loan_terms WITH (security_invoker=true) AS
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

CREATE OR REPLACE VIEW loan_postings WITH (security_invoker=true) AS
SELECT t.budget_id,t.account_id,t.date,t.amount,t.id FROM transactions t
JOIN loan_metadata lm ON lm.account_id=t.account_id AND NOT lm.deleted
WHERE NOT t.deleted AND t.status<>'REJECTED' AND
 (t.amount<=0 OR NOT EXISTS (SELECT FROM loan_groups g WHERE g.budget_id=t.budget_id
 AND g.source_id=t.account_id AND g.effective_on<=t.date::date))
UNION ALL SELECT budget_id,account_id,date,amount,id FROM linked_loan_payments;

-- The prepaid part of each posting, never more than what was posted.
CREATE VIEW loan_prepaid WITH (security_invoker=true) AS
SELECT p.budget_id,p.account_id,p.id,p.date,least(coalesce(x.amount,p.amount),p.amount) AS amount
FROM loan_prepayments x JOIN loan_postings p ON p.id=x.payment_id AND p.account_id=x.account_id
WHERE p.amount>0;

-- +goose Down
-- Balances fall back to counting a prepayment on the EMI date; lowered EMIs stay in the history.
DROP VIEW loan_prepaid;
DELETE FROM loan_splits s WHERE s.kind='prepayment' AND NOT EXISTS (SELECT FROM loan_prepayments x WHERE x.emi_revision=s.revision);
UPDATE loan_splits SET kind='terms' WHERE kind='prepayment';
CREATE OR REPLACE VIEW loan_terms WITH (security_invoker=true) AS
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
DROP VIEW loan_postings;
CREATE VIEW loan_postings WITH (security_invoker=true) AS
SELECT t.budget_id,t.account_id,t.date,t.amount FROM transactions t
JOIN loan_metadata lm ON lm.account_id=t.account_id AND NOT lm.deleted
WHERE NOT t.deleted AND t.status<>'REJECTED' AND
 (t.amount<=0 OR NOT EXISTS (SELECT FROM loan_groups g WHERE g.budget_id=t.budget_id
 AND g.source_id=t.account_id AND g.effective_on<=t.date::date))
UNION ALL SELECT budget_id,account_id,date,amount FROM linked_loan_payments;
DROP TABLE loan_prepayments;
ALTER TABLE loan_splits DROP CONSTRAINT loan_splits_kind_check,
 ADD CONSTRAINT loan_splits_kind_check CHECK (kind IN ('terms','link','removed'));
