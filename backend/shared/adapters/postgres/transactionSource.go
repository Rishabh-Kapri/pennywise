package postgres

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type transactionSourceRepo struct {
	transactionSourceStore
	transactionSourceMatcher
}

// transactionSourceStore keeps which messages and statement lines made a transaction.
type transactionSourceStore struct {
	BaseRepository
}

func NewTransactionSourceRepository(pool *pgxpool.Pool) repository.TransactionSourceRepository {
	base := NewBaseRepository(pool)
	return &transactionSourceRepo{transactionSourceStore{base}, transactionSourceMatcher{base}}
}

func (r *transactionSourceStore) RecordFromPipeline(
	ctx context.Context,
	budgetID, transactionID uuid.UUID,
	s model.MessageSource,
) (bool, error) {
	return r.execChanged(ctx, `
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
	`,
		budgetID, transactionID, s.Kind, s.Text,
		s.Channel, s.Merchant, s.VPA, s.Ref, s.AccountHint, s.Direction,
		s.Amount, s.Currency, s.OccurredOn, s.OccurredAt, s.MailAccount, s.SMSOrigin,
	)
}

func (r *transactionSourceStore) LookupKey(
	ctx context.Context,
	budgetID, transactionID uuid.UUID,
) (*model.LookupKey, error) {
	key, err := queryOne(ctx, r, byName[model.LookupKey], `
		SELECT channel, merchant
		FROM transaction_sources
		WHERE budget_id = $1 AND transaction_id = $2 AND channel IS NOT NULL AND merchant IS NOT NULL
		ORDER BY created_at
		LIMIT 1
	`, budgetID, transactionID)
	return key, orNotFound(err, nil)
}

// ListByTransaction implements [repository.TransactionSourceRepository].
func (r *transactionSourceStore) ListByTransaction(
	ctx context.Context,
	budgetID, transactionID uuid.UUID,
) ([]model.TransactionSource, error) {
	return queryList(ctx, r, byName[model.TransactionSource], `
		SELECT id, kind, origin, raw_text, channel, merchant, vpa, ref, account_hint, direction,
		       amount::float8, currency, to_char(occurred_on, 'YYYY-MM-DD') AS occurred_on, occurred_at, rewards_points AS reward_points, created_at, mail_account,sms_origin,
 (SELECT imported_by FROM statement_imports i WHERE i.budget_id=transaction_sources.budget_id AND i.id=transaction_sources.statement_import_id) AS imported_by
		FROM transaction_sources
		WHERE budget_id = $1 AND transaction_id = $2
		ORDER BY created_at, id
	`, budgetID, transactionID)
}

// RefsByTransaction implements [repository.TransactionSourceRepository].
func (r *transactionSourceStore) RefsByTransaction(
	ctx context.Context,
	budgetID uuid.UUID,
	transactionIDs []uuid.UUID,
) (map[uuid.UUID][]string, error) {
	return queryMap[uuid.UUID, []string](ctx, r, `
		SELECT transaction_id, array_agg(ref)
		FROM transaction_sources
		WHERE budget_id = $1 AND transaction_id = ANY($2) AND ref IS NOT NULL AND kind <> 'STATEMENT_LINE'
		GROUP BY transaction_id
	`, budgetID, transactionIDs)
}

// ReplaceStatementLines implements [repository.TransactionSourceRepository].
// Run it inside a transaction (DBTxn) so a failure leaves the old lines.
func (r *transactionSourceStore) ReplaceStatementLines(
	ctx context.Context,
	budgetID, importID uuid.UUID,
	lines []model.StatementLineSource,
) error {
	if err := r.exec(ctx, `
		DELETE FROM transaction_sources
		WHERE budget_id = $1 AND statement_import_id = $2 AND kind = 'STATEMENT_LINE'
	`, budgetID, importID); err != nil {
		return err
	}
	for _, l := range lines {
		if err := r.exec(ctx, `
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
