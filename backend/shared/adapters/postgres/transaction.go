package postgres

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type transactionRepo struct {
	transactionReader
	transactionWriter
	transactionDeduper
}

type transactionReader struct {
	BaseRepository
}

func NewTransactionRepository(pool *pgxpool.Pool) repository.TransactionRepository {
	base := NewBaseRepository(pool)
	writer := transactionWriter{base}
	return &transactionRepo{transactionReader{base}, writer, transactionDeduper{base, writer}}
}

// transactionStatus resolves transactions.status read from a database whose column
// predates the NOT NULL default (migrations/sql/00004_transactions.sql): rows imported before it
// hold NULL, which cannot be scanned into the non-pointer model field. They are
// MANUAL, the value the column default would have written. Every read of the
// column selects this so a legacy row stays editable instead of failing its lookup.
const transactionStatus = `COALESCE(NULLIF(transactions.status::text, ''), 'MANUAL') AS status`

const transactionColumns = `transactions.id, transactions.budget_id, transactions.date,
	transactions.payee_id, transactions.category_id, transactions.category_parts, transactions.account_id,
	COALESCE(transactions.note, '') AS note, transactions.amount, ` + transactionStatus + `,
	transactions.raw_bank_text, transactions.summary,
	transactions.transfer_account_id, transactions.transfer_transaction_id, transactions.tag_ids,
	transactions.location_lat, transactions.location_lng, transactions.location_name, transactions.location_source,
	transactions.created_at, transactions.updated_at, transactions.version`

const transactionNameColumns = `accounts.name AS account_name, payees.name AS payee_name, categories.name AS category_name`

func (r *transactionReader) GetAll(
	ctx context.Context,
	budgetId uuid.UUID,
	filter *model.TransactionFilter,
) ([]model.Transaction, error) {
	if filter == nil {
		filter = &model.TransactionFilter{}
	}
	return queryAll(ctx, r, byName[model.Transaction], `
		SELECT `+transactionColumns+` FROM transactions
		WHERE deleted = FALSE AND budget_id = $1 AND (COALESCE(cardinality($2::uuid[]), 0) = 0 OR account_id = ANY($2))
			AND ($3::text IS NULL OR date >= $3) AND ($4::text IS NULL OR date <= $4)
		ORDER BY date DESC, updated_at DESC`, budgetId, filter.AccountIDs, filter.StartDate, filter.EndDate)
}

func (r *transactionReader) GetById(ctx context.Context, budgetId uuid.UUID, id uuid.UUID) (*model.Transaction, error) {
	return queryOne(ctx, r, byName[model.Transaction], `
		SELECT `+transactionColumns+`, `+transactionNameColumns+`
		FROM transactions
		LEFT JOIN accounts ON transactions.account_id = accounts.id
		LEFT JOIN payees ON transactions.payee_id = payees.id
		LEFT JOIN categories ON transactions.category_id = categories.id
		WHERE transactions.budget_id = $1 AND transactions.id = $2 AND transactions.deleted = FALSE`, budgetId, id)
}
