package postgres

import (
	"context"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"

	"github.com/google/uuid"
)

// transactionSourceMatcher finds the transaction a message or statement line is about.
type transactionSourceMatcher struct {
	BaseRepository
}

// FindCrossChannel implements [repository.TransactionSourceRepository]. A
// transaction already holding a different message of this kind is left out:
// a channel sends one message per payment.
func (r *transactionSourceMatcher) FindCrossChannel(
	ctx context.Context,
	q model.SourceMatchQuery,
) ([]model.SourceMatchCandidate, error) {
	return queryAll(ctx, r, byName[model.SourceMatchCandidate], `
		SELECT t.id AS transaction_id, t.payee_id, t.category_id, t.created_at, s.occurred_at,
		       COALESCE(s.ref, '') AS ref, s.kind::text, COALESCE(p.name, '') AS payee_name, t.date::date::text AS date
		FROM transaction_sources s
		JOIN transactions t ON t.id = s.transaction_id AND t.deleted = FALSE
		LEFT JOIN payees p ON p.id = t.payee_id
		WHERE s.budget_id = $1 AND t.budget_id = $1 AND t.account_id = $2
		  AND (t.amount = round($3::numeric, 2)
			-- "Same payment" keeps the bill's amount. The next bank
			-- message must agree exactly with the confirmed bank amount.
			OR (t.amount < 0 AND $3 < 0 AND abs(t.amount - round($3::numeric, 2)) <= 1
			  AND s.amount = -round($3::numeric, 2) AND s.direction = 'DEBIT'
			  AND COALESCE(s.currency, 'INR') = 'INR'
			  AND EXISTS (SELECT 1 FROM receipt_uploads u WHERE u.budget_id = $1 AND u.transaction_id = t.id)))
		  AND s.kind IN ('EMAIL', 'SMS') AND s.kind <> $4
		  AND s.occurred_on = $5::date
		  AND NOT EXISTS (
			SELECT 1 FROM transaction_sources o
			WHERE o.transaction_id = t.id AND o.kind = $4 AND o.raw_text <> $6
		  )
		ORDER BY t.created_at DESC
		LIMIT 10
	`, q.BudgetID, q.AccountID, q.Amount, q.Kind, q.On.Format(time.DateOnly), q.Text)
}

// PastUPIPayments implements [repository.TransactionSourceRepository].
func (r *transactionSourceMatcher) PastUPIPayments(
	ctx context.Context,
	q model.PastPaymentQuery,
) ([]model.PastPayment, error) {
	limit := q.Limit
	if limit <= 0 {
		limit = 300
	}
	return queryAll(ctx, r, byName[model.PastPayment], `
		SELECT id AS transaction_id, merchant, vpa, payee AS payee_name, category AS category_name, amount, occurred_at FROM (
			SELECT DISTINCT ON (t.id)
				t.id, COALESCE(s.merchant, '') AS merchant, COALESCE(s.vpa, '') AS vpa,
				p.name AS payee, c.name AS category, -t.amount AS amount,
				s.occurred_at, t.date::date AS day
			FROM transactions t
			JOIN transaction_sources s ON s.transaction_id = t.id AND s.budget_id = $1 AND s.channel = 'UPI'
			JOIN payees p ON p.id = t.payee_id
			JOIN categories c ON c.id = t.category_id
			WHERE t.budget_id = $1 AND t.deleted = FALSE
			  AND t.status IN ('APPROVED', 'MANUAL')
			  AND t.transfer_account_id IS NULL AND t.category_parts IS NULL
			  AND t.amount BETWEEN -round($3::numeric, 2) AND -round($2::numeric, 2)
			  AND t.date::date >= $4::date
			ORDER BY t.id, s.created_at
		) found
		ORDER BY day DESC
		LIMIT $5
	`, q.BudgetID, q.MinAmount, q.MaxAmount, q.Since.Format(time.DateOnly), limit)
}

// FindUnsourced implements [repository.TransactionSourceRepository].
func (r *transactionSourceMatcher) FindUnsourced(
	ctx context.Context,
	q model.SourceMatchQuery,
	days int,
) ([]model.UnsourcedMatch, error) {
	return queryAll(ctx, r, byName[model.UnsourcedMatch], `
		SELECT t.id AS transaction_id, t.date::date::text AS date, COALESCE(p.name, '') AS payee_name, t.amount::float8
		FROM transactions t
		LEFT JOIN payees p ON p.id = t.payee_id
		WHERE t.budget_id = $1 AND t.account_id = $2 AND t.deleted = FALSE
		  AND (t.amount = round($3::numeric, 2)
			-- A shop rounds to the rupee and its bill doesn't always say so.
			-- receiptUploadRepo.Payments allows the same the other way round.
			OR (t.amount < 0 AND $3 < 0 AND abs(t.amount - round($3::numeric, 2)) <= 1
			  AND t.transfer_account_id IS NULL AND t.status IS DISTINCT FROM 'REJECTED'
			  AND EXISTS (SELECT 1 FROM receipt_uploads u WHERE u.budget_id = $1 AND u.transaction_id = t.id)))
		  AND t.date::date BETWEEN $4::date - $5::int AND $4::date + $5::int
		  AND NOT EXISTS (
			SELECT 1 FROM transaction_sources s
			WHERE s.transaction_id = t.id AND s.kind IN ('EMAIL', 'SMS')
		  )
		ORDER BY abs(t.amount - round($3::numeric, 2)), abs(t.date::date - $4::date), t.created_at
		LIMIT 10
	`, q.BudgetID, q.AccountID, q.Amount, q.On.Format(time.DateOnly), days)
}

// PastStatementChoices implements [repository.TransactionSourceRepository].
// The key expression must stay in step with model.StatementTextKey.
func (r *transactionSourceMatcher) PastStatementChoices(
	ctx context.Context,
	budgetID uuid.UUID,
	keys []string,
) (map[string]model.StatementPastChoice, error) {
	type keyedChoice struct {
		Key string
		model.StatementPastChoice
	}
	choices, err := queryAll(ctx, r, byName[keyedChoice], `
		SELECT key, payees[1] AS payee_name,
			CASE WHEN cardinality(categories) = 1 OR categories[1] IN (categories[2], categories[3]) THEN categories[1] END AS category_id
		FROM (
			SELECT k.key, array_agg(p.name ORDER BY t.date DESC, t.created_at DESC) AS payees,
				array_agg(CASE WHEN t.category_parts IS NULL THEN t.category_id END ORDER BY t.date DESC, t.created_at DESC) AS categories
			FROM transaction_sources ts
			CROSS JOIN LATERAL (
				SELECT regexp_replace(lower(ts.raw_text), '[^a-z]', '', 'g') AS key
			) k
			JOIN transactions t ON t.id = ts.transaction_id AND t.deleted = FALSE
			JOIN payees p ON p.id = t.payee_id AND p.deleted = FALSE
			WHERE ts.budget_id = $1 AND ts.kind = 'STATEMENT_LINE' AND k.key = ANY($2)
				AND t.status IN ('APPROVED', 'MANUAL')
			GROUP BY k.key
		) past
	`, budgetID, keys)
	if err != nil {
		return nil, err
	}
	out := map[string]model.StatementPastChoice{}
	for _, c := range choices {
		out[c.Key] = c.StatementPastChoice
	}
	return out, nil
}

// FindTransferByRef matches a later alert to the generated side of a transfer.
// Leave ambiguous references and conflicting evidence to duplicate review.
func (r *transactionSourceMatcher) FindTransferByRef(ctx context.Context, q model.SourceMatchQuery, ref string, days int) (*model.SourceMatchCandidate, error) {
	found, err := queryAll(ctx, r, byName[model.SourceMatchCandidate], `
 SELECT t.id AS transaction_id,t.created_at FROM transactions t
 JOIN transactions o ON o.id=t.transfer_transaction_id AND o.transfer_transaction_id=t.id
 AND o.budget_id=t.budget_id AND o.account_id=t.transfer_account_id AND o.transfer_account_id=t.account_id
 AND o.account_id<>t.account_id AND o.amount=-t.amount
 WHERE t.budget_id=$1 AND t.account_id=$2 AND t.amount=round($3::numeric,2)
 AND t.date::date BETWEEN $4::date - $5::int AND $4::date + $5::int
 AND NOT t.deleted AND NOT o.deleted AND t.status<>'REJECTED' AND o.status<>'REJECTED'
 AND EXISTS(SELECT FROM transaction_sources s WHERE s.budget_id=$1 AND s.transaction_id=o.id
 AND upper(trim(s.ref))=$6 AND s.amount=abs(o.amount) AND (s.currency IS NULL OR s.currency='INR')
 AND s.direction=CASE WHEN o.amount<0 THEN 'DEBIT' ELSE 'CREDIT' END AND s.kind IN ('EMAIL','SMS'))
 AND NOT EXISTS(SELECT FROM transaction_sources s WHERE s.budget_id=$1 AND s.transaction_id=t.id
 AND ((s.kind=$7 AND s.raw_text<>$8) OR (s.ref IS NOT NULL AND upper(trim(s.ref))<>$6)))
 ORDER BY t.id LIMIT 2 FOR UPDATE OF t`, q.BudgetID, q.AccountID, q.Amount, q.On.Format(time.DateOnly), days, ref, q.Kind, q.Text)
	if err != nil || len(found) != 1 {
		return nil, err
	}
	return &found[0], nil
}
