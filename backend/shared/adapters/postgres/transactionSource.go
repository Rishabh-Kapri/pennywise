package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type transactionSourceRepo struct {
	BaseRepository
}

func NewTransactionSourceRepository(pool *pgxpool.Pool) repository.TransactionSourceRepository {
	return &transactionSourceRepo{BaseRepository: NewBaseRepository(pool)}
}

func (r *transactionSourceRepo) RecordFromPipeline(
	ctx context.Context,
	budgetID, transactionID uuid.UUID,
	s model.MessageSource,
) (bool, error) {
	tag, err := r.Executor(ctx).Exec(ctx, `
		INSERT INTO transaction_sources (
			budget_id, transaction_id, kind, raw_text, origin,
			channel, merchant, vpa, ref, account_hint, direction,
			amount, currency, occurred_on, occurred_at, mail_account, sms_origin
		) VALUES (
			$1, $2, $3, $4, 'PIPELINE',
			NULLIF($5, ''), NULLIF($6, ''), NULLIF($7, ''), NULLIF($8, ''), NULLIF($9, ''), NULLIF($10, ''),
			NULLIF($11, '')::numeric, NULLIF($12, ''), $13::date, $14,lower($15),$16
		)
		ON CONFLICT (transaction_id, kind) DO NOTHING
	`, budgetID, transactionID, s.Kind, s.Text,
		s.Channel, s.Merchant, s.VPA, s.Ref, s.AccountHint, s.Direction,
		s.Amount, s.Currency, s.OccurredOn, s.OccurredAt, s.MailAccount, s.SMSOrigin)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func (r *transactionSourceRepo) LookupKey(
	ctx context.Context,
	budgetID, transactionID uuid.UUID,
) (*model.LookupKey, error) {
	var key model.LookupKey
	err := r.Executor(ctx).QueryRow(ctx, `
		SELECT channel, merchant
		FROM transaction_sources
		WHERE budget_id = $1 AND transaction_id = $2 AND channel IS NOT NULL AND merchant IS NOT NULL
		ORDER BY created_at
		LIMIT 1
	`, budgetID, transactionID).Scan(&key.Channel, &key.Merchant)
	if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, repository.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &key, nil
}

// ListByTransaction implements [repository.TransactionSourceRepository].
func (r *transactionSourceRepo) ListByTransaction(
	ctx context.Context,
	budgetID, transactionID uuid.UUID,
) ([]model.TransactionSource, error) {
	rows, err := r.Executor(ctx).Query(ctx, `
		SELECT id, kind, origin, raw_text, channel, merchant, vpa, ref, account_hint, direction,
		       amount::float8, currency, to_char(occurred_on, 'YYYY-MM-DD'), occurred_at, rewards_points, created_at, mail_account,sms_origin,
 (SELECT imported_by FROM statement_imports i WHERE i.budget_id=transaction_sources.budget_id AND i.id=transaction_sources.statement_import_id)
		FROM transaction_sources
		WHERE budget_id = $1 AND transaction_id = $2
		ORDER BY created_at, id
	`, budgetID, transactionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	sources := []model.TransactionSource{}
	for rows.Next() {
		var s model.TransactionSource
		if err := rows.Scan(
			&s.ID, &s.Kind, &s.Origin, &s.RawText, &s.Channel, &s.Merchant, &s.VPA, &s.Ref, &s.AccountHint,
			&s.Direction, &s.Amount, &s.Currency, &s.OccurredOn, &s.OccurredAt, &s.RewardPoints, &s.CreatedAt, &s.MailAccount, &s.SMSOrigin, &s.ImportedBy,
		); err != nil {
			return nil, err
		}
		sources = append(sources, s)
	}
	return sources, rows.Err()
}

// FindCrossChannel implements [repository.TransactionSourceRepository]. A
// transaction already holding a different message of this kind is left out:
// a channel sends one message per payment.
func (r *transactionSourceRepo) FindCrossChannel(
	ctx context.Context,
	q model.SourceMatchQuery,
) ([]model.SourceMatchCandidate, error) {
	rows, err := r.Executor(ctx).Query(ctx, `
		SELECT t.id, t.payee_id, t.category_id, t.created_at, s.occurred_at,
		       COALESCE(s.ref, ''), s.kind::text, COALESCE(p.name, ''), t.date::date::text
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
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var found []model.SourceMatchCandidate
	for rows.Next() {
		var c model.SourceMatchCandidate
		if err := rows.Scan(
			&c.TransactionID, &c.PayeeID, &c.CategoryID, &c.CreatedAt, &c.OccurredAt,
			&c.Ref, &c.Kind, &c.PayeeName, &c.Date,
		); err != nil {
			return nil, err
		}
		found = append(found, c)
	}
	return found, rows.Err()
}

// PastUPIPayments implements [repository.TransactionSourceRepository].
func (r *transactionSourceRepo) PastUPIPayments(
	ctx context.Context,
	q model.PastPaymentQuery,
) ([]model.PastPayment, error) {
	limit := q.Limit
	if limit <= 0 {
		limit = 300
	}
	rows, err := r.Executor(ctx).Query(ctx, `
		SELECT id, merchant, vpa, payee, category, amount, occurred_at FROM (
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
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var found []model.PastPayment
	for rows.Next() {
		var p model.PastPayment
		if err := rows.Scan(
			&p.TransactionID, &p.Merchant, &p.VPA, &p.PayeeName, &p.CategoryName, &p.Amount, &p.OccurredAt,
		); err != nil {
			return nil, err
		}
		found = append(found, p)
	}
	return found, rows.Err()
}

// FindUnsourced implements [repository.TransactionSourceRepository].
func (r *transactionSourceRepo) FindUnsourced(
	ctx context.Context,
	q model.SourceMatchQuery,
	days int,
) ([]model.UnsourcedMatch, error) {
	rows, err := r.Executor(ctx).Query(ctx, `
		SELECT t.id, t.date::date::text, COALESCE(p.name, ''), t.amount::float8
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
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var found []model.UnsourcedMatch
	for rows.Next() {
		var m model.UnsourcedMatch
		if err := rows.Scan(&m.TransactionID, &m.Date, &m.PayeeName, &m.Amount); err != nil {
			return nil, err
		}
		found = append(found, m)
	}
	return found, rows.Err()
}

// RefsByTransaction implements [repository.TransactionSourceRepository].
func (r *transactionSourceRepo) RefsByTransaction(
	ctx context.Context,
	budgetID uuid.UUID,
	transactionIDs []uuid.UUID,
) (map[uuid.UUID][]string, error) {
	out := map[uuid.UUID][]string{}
	if len(transactionIDs) == 0 {
		return out, nil
	}
	rows, err := r.Executor(ctx).Query(ctx, `
		SELECT transaction_id, ref
		FROM transaction_sources
		WHERE budget_id = $1 AND transaction_id = ANY($2) AND ref IS NOT NULL AND kind <> 'STATEMENT_LINE'
	`, budgetID, transactionIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var ref string
		if err := rows.Scan(&id, &ref); err != nil {
			return nil, err
		}
		out[id] = append(out[id], ref)
	}
	return out, rows.Err()
}

// PastStatementChoices implements [repository.TransactionSourceRepository].
// The key expression must stay in step with model.StatementTextKey.
func (r *transactionSourceRepo) PastStatementChoices(
	ctx context.Context,
	budgetID uuid.UUID,
	keys []string,
) (map[string]model.StatementPastChoice, error) {
	out := map[string]model.StatementPastChoice{}
	if len(keys) == 0 {
		return out, nil
	}
	rows, err := r.Executor(ctx).Query(ctx, `
		SELECT DISTINCT ON (k.key) k.key, p.name, CASE WHEN t.category_parts IS NULL THEN t.category_id END
		FROM transaction_sources ts
		CROSS JOIN LATERAL (
			SELECT regexp_replace(lower(ts.raw_text), '[^a-z]', '', 'g') AS key
		) k
		JOIN transactions t ON t.id = ts.transaction_id AND t.deleted = FALSE
		JOIN payees p ON p.id = t.payee_id AND p.deleted = FALSE
		WHERE ts.budget_id = $1 AND ts.kind = 'STATEMENT_LINE' AND k.key = ANY($2)
		ORDER BY k.key, t.date DESC, t.created_at DESC
	`, budgetID, keys)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var key string
		var c model.StatementPastChoice
		if err := rows.Scan(&key, &c.PayeeName, &c.CategoryID); err != nil {
			return nil, err
		}
		out[key] = c
	}
	return out, rows.Err()
}

// ReplaceStatementLines implements [repository.TransactionSourceRepository].
// Run it inside a transaction (DBTxn) so a failure leaves the old lines.
func (r *transactionSourceRepo) ReplaceStatementLines(
	ctx context.Context,
	budgetID, importID uuid.UUID,
	lines []model.StatementLineSource,
) error {
	ex := r.Executor(ctx)
	if _, err := ex.Exec(ctx, `
		DELETE FROM transaction_sources
		WHERE budget_id = $1 AND statement_import_id = $2 AND kind = 'STATEMENT_LINE'
	`, budgetID, importID); err != nil {
		return err
	}
	for _, l := range lines {
		if _, err := ex.Exec(ctx, `
			INSERT INTO transaction_sources (
				budget_id, transaction_id, kind, raw_text, origin,
				channel, merchant, vpa, ref, account_hint, direction,
				amount, currency, occurred_on, rewards_points, statement_import_id, occurred_at
			) VALUES (
				$1, $2, 'STATEMENT_LINE', $3, 'PIPELINE',
				NULLIF($4, ''), NULLIF($5, ''), NULLIF($6, ''), NULLIF($7, ''), NULLIF($8, ''), NULLIF($9, ''),
				$10, NULLIF($11, ''), NULLIF($12, '')::date, $13, $14, $15
			)
			ON CONFLICT (transaction_id, kind) DO UPDATE SET
				raw_text = EXCLUDED.raw_text, origin = 'PIPELINE',
				channel = EXCLUDED.channel, merchant = EXCLUDED.merchant, vpa = EXCLUDED.vpa,
				ref = EXCLUDED.ref, account_hint = EXCLUDED.account_hint, direction = EXCLUDED.direction,
				amount = EXCLUDED.amount, currency = EXCLUDED.currency, occurred_on = EXCLUDED.occurred_on,
				rewards_points = EXCLUDED.rewards_points, statement_import_id = EXCLUDED.statement_import_id,
				occurred_at = EXCLUDED.occurred_at,
				updated_at = now()
		`, budgetID, l.TransactionID, l.RawText,
			l.Channel, l.Merchant, l.VPA, l.Ref, l.AccountHint, l.Direction,
			l.Amount, l.Currency, l.OccurredOn, l.RewardsPoints, importID, l.OccurredAt); err != nil {
			return err
		}
	}
	return nil
}

// FindTransferByRef matches a later alert to the generated side of a transfer.
// Leave ambiguous references and conflicting evidence to duplicate review.
func (r *transactionSourceRepo) FindTransferByRef(ctx context.Context, q model.SourceMatchQuery, ref string, days int) (*model.SourceMatchCandidate, error) {
	rows, err := r.Executor(ctx).Query(ctx, `
 SELECT t.id,t.created_at FROM transactions t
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
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var candidate *model.SourceMatchCandidate
	for rows.Next() {
		if candidate != nil {
			return nil, nil
		}
		candidate = &model.SourceMatchCandidate{}
		if err := rows.Scan(&candidate.TransactionID, &candidate.CreatedAt); err != nil {
			return nil, err
		}
	}
	return candidate, rows.Err()
}
