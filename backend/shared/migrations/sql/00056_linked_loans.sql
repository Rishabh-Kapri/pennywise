-- +goose Up
-- One version per edit. The bank transaction and its loan-side credit remain intact.
CREATE TABLE loan_splits (
 revision bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 budget_id uuid NOT NULL,
 source_id uuid NOT NULL,
 operation_id uuid NOT NULL,
 effective_on date NOT NULL,
 payment_id uuid REFERENCES transactions(id) ON DELETE CASCADE,
 payment_version bigint,
 CHECK ((payment_id IS NULL) = (payment_version IS NULL)),
 FOREIGN KEY (budget_id,source_id) REFERENCES accounts(budget_id,id),
 FOREIGN KEY (budget_id,operation_id) REFERENCES audit_operations(budget_id,id)
);
CREATE INDEX loan_split_lookup ON loan_splits(budget_id,source_id,payment_id,effective_on DESC,revision DESC);
CREATE TABLE loan_split_parts (
 revision bigint REFERENCES loan_splits ON DELETE CASCADE,
 account_id uuid REFERENCES loan_metadata(account_id),
 amount numeric(12,2) NOT NULL CHECK (amount>=0),
 rate numeric(6,3) NOT NULL CHECK (rate>=0),
 PRIMARY KEY (revision,account_id)
);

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

-- +goose Down
DROP VIEW loan_postings,loan_terms;
DROP VIEW linked_loan_payments;
DROP TABLE loan_split_parts,loan_splits;
