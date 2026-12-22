-- +goose Up
-- The user's word that a card statement is settled, when no payment shows it.
CREATE TABLE card_due_confirmations (
 statement_id uuid NOT NULL REFERENCES statement_imports(id) ON DELETE CASCADE,
 account_id uuid NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
 confirmed_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY (statement_id,account_id)
);

-- What each card's newest statement asks for and what has been paid since.
-- Worked out on read, so importing the statement again or editing a payment
-- can't count anything twice. A payment is a transfer into the card, or a
-- credit of exactly the total; other credits are refunds, which banks set
-- against the next statement.
CREATE VIEW card_dues WITH (security_invoker=true) AS
SELECT d.*,(SELECT coalesce(sum(t.amount),0)::numeric(14,2) FROM transactions t WHERE t.budget_id=d.budget_id AND t.account_id=d.account_id
  AND t.amount>0 AND NOT t.deleted AND t.status<>'REJECTED' AND t.date::date>d.closed_on
  AND (t.transfer_account_id IS NOT NULL OR t.amount::numeric(14,2)=d.total)) AS paid,
 (SELECT coalesce(-sum(t.amount),0)::numeric(14,2) FROM transactions t WHERE t.budget_id=d.budget_id AND t.account_id=d.account_id
  AND t.amount<0 AND NOT t.deleted AND t.status<>'REJECTED' AND t.date::date>d.closed_on) AS new_spending,
 EXISTS (SELECT FROM card_due_confirmations c WHERE c.statement_id=d.statement_id AND c.account_id=d.account_id) AS confirmed
FROM (
 SELECT DISTINCT ON (a.id) i.budget_id,a.id AS account_id,a.name,i.id AS statement_id,
  coalesce(s->>'statementDate',s->>'periodEnd')::date AS closed_on,(s->>'dueDate')::date AS due_date,
  (s->>'totalDue')::numeric(14,2) AS total,(s->>'minimumDue')::numeric(14,2) AS minimum
 FROM statement_imports i CROSS JOIN LATERAL jsonb_array_elements(i.sections) s
 JOIN accounts a ON a.id::text=s->>'accountId' AND a.budget_id=i.budget_id AND a.type='creditCard' AND NOT a.deleted AND NOT a.closed
 WHERE NOT i.deleted AND i.status='ready' AND s->>'totalDue' IS NOT NULL AND s->>'dueDate' IS NOT NULL
  AND coalesce(s->>'statementDate',s->>'periodEnd') IS NOT NULL
 ORDER BY a.id,coalesce(s->>'statementDate',s->>'periodEnd') DESC,i.created_at DESC
) d WHERE d.total>0;

-- +goose Down
DROP VIEW card_dues;
DROP TABLE card_due_confirmations;
