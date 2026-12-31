package postgres

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type transactionDocumentRepo struct {
	BaseRepository
}

func NewTransactionDocumentRepository(pool *pgxpool.Pool) repository.TransactionDocumentRepository {
	return &transactionDocumentRepo{BaseRepository: NewBaseRepository(pool)}
}

// Apply the same predicate before pagination, content retrieval and deletion.
// Its arguments are documentReaders, from arg on. A bill's PDF follows the
// sharing of the mailbox it came from, not of uploaded documents.
func visibleDocument(arg int) string {
	return fmt.Sprintf(` AND CASE WHEN transaction_documents.mailbox<>'' THEN transaction_documents.mailbox=ANY($%d::text[])
	ELSE transaction_documents.mime_type <> 'application/pdf' OR transaction_documents.uploaded_by=ANY($%d::uuid[]) END`, arg+1, arg)
}

func documentReaders(ctx context.Context) []any {
	return []any{utils.OriginalReaders(ctx), utils.ReadableMailboxes(ctx)}
}

const transactionDocumentColumns = `transaction_documents.id,
	transaction_documents.budget_id,
	transaction_documents.transaction_id,
	transaction_documents.file_name,
	transaction_documents.mime_type,
	transaction_documents.size_bytes,
	transaction_documents.storage_path,
	transaction_documents.mailbox<>'' AS from_bill,
	transaction_documents.mailbox<>'' AND transaction_documents.mime_type='` + emailedReceiptMime + `' AS emailed_receipt,
	transaction_documents.deleted,
	transaction_documents.created_at,
	transaction_documents.updated_at`

func (r *transactionDocumentRepo) GetByTransactionId(
	ctx context.Context,
	budgetId uuid.UUID,
	transactionId uuid.UUID,
) ([]model.TransactionDocument, error) {
	return queryList(ctx, r, byName[model.TransactionDocument],
		`SELECT `+transactionDocumentColumns+`
		 FROM transaction_documents
		 WHERE budget_id = $1 AND transaction_id = $2 AND deleted = FALSE`+visibleDocument(3)+` ORDER BY created_at ASC`,
		append([]any{budgetId, transactionId}, documentReaders(ctx)...)...)
}

func (r *transactionDocumentRepo) GetById(
	ctx context.Context,
	budgetId uuid.UUID,
	id uuid.UUID,
) (*model.TransactionDocument, error) {
	return queryOne(ctx, r, byName[model.TransactionDocument],
		`SELECT `+transactionDocumentColumns+`
		 FROM transaction_documents
		 WHERE budget_id = $1 AND id = $2 AND deleted = FALSE`+visibleDocument(3),
		append([]any{budgetId, id}, documentReaders(ctx)...)...)
}

// documentSearchConditions builds the WHERE fragment shared by the page query
// and its COUNT, so the two can never drift and report a total the page
// contradicts. Both start at $1, so callers pass the same args to each.
//
// The transactions join is INNER, not LEFT: a document whose transaction was
// hard-deleted has no context to show and no target to click through to, so it
// has no place in the library.
func documentSearchConditions(ctx context.Context, budgetId uuid.UUID, filter model.DocumentFilter) (string, []any) {
	const readers = 2 // where documentReaders start
	where := `transaction_documents.budget_id = $1
		AND transaction_documents.deleted = FALSE
		AND transactions.deleted = FALSE` + visibleDocument(readers)
	args := append([]any{budgetId}, documentReaders(ctx)...)

	if search := strings.TrimSpace(filter.Search); search != "" {
		args = append(args, "%"+search+"%")
		// COALESCE so an unset payee matches on file name alone rather than
		// dropping the row: NULL ILIKE anything is NULL, not false.
		where += fmt.Sprintf(
			` AND (transaction_documents.file_name ILIKE $%[1]d OR COALESCE(payees.name, '') ILIKE $%[1]d OR EXISTS (
	SELECT 1 FROM receipt_reads r WHERE r.transaction_id = transaction_documents.transaction_id
	AND r.document_ids @> ARRAY[transaction_documents.id]%[2]s
	AND (r.receipt->>'shop' ILIKE $%[1]d OR EXISTS (SELECT 1 FROM jsonb_path_query(r.receipt, '$.items[*]') item
		WHERE item->>'name' ILIKE $%[1]d OR item->>'what' ILIKE $%[1]d))))`,
			len(args), visibleReading(readers),
		)
	}

	switch filter.Kind {
	case model.DocumentKindImage:
		where += ` AND transaction_documents.mime_type LIKE 'image/%'`
	case model.DocumentKindPDF:
		where += ` AND transaction_documents.mime_type = 'application/pdf'`
	}

	if len(filter.TransactionIDs) > 0 {
		args = append(args, filter.TransactionIDs)
		where += fmt.Sprintf(` AND transactions.id = ANY($%d)`, len(args))
	}
	if filter.StartDate != "" {
		args = append(args, filter.StartDate)
		where += fmt.Sprintf(` AND transactions.date >= $%d`, len(args))
	}
	if filter.EndDate != "" {
		args = append(args, filter.EndDate)
		where += fmt.Sprintf(` AND transactions.date <= $%d`, len(args))
	}

	return where, args
}

const documentSearchJoins = `FROM transaction_documents
	JOIN transactions ON transactions.id = transaction_documents.transaction_id
	LEFT JOIN payees ON transactions.payee_id = payees.id
	LEFT JOIN accounts ON transactions.account_id = accounts.id
	LEFT JOIN categories ON transactions.category_id = categories.id`

func (r *transactionDocumentRepo) Search(
	ctx context.Context,
	budgetId uuid.UUID,
	filter model.DocumentFilter,
) (model.DocumentLibraryResponse, error) {
	where, args := documentSearchConditions(ctx, budgetId, filter)

	total, err := queryValue[int](ctx, r, `SELECT COUNT(*) `+documentSearchJoins+` WHERE `+where, args...)
	if err != nil {
		return model.DocumentLibraryResponse{}, err
	}

	limit := filter.Limit
	if limit <= 0 {
		limit = 50
	}
	offset := max(filter.Offset, 0)

	// Fetch one past the page so HasMore is known without a second count
	// against a total that a concurrent upload may already have moved.
	pageArgs := append(append([]any{}, args...), limit+1, offset)
	items, err := queryList(ctx, r, byName[model.DocumentListItem],
		`SELECT `+transactionDocumentColumns+`,
			transactions.date AS transaction_date,
			transactions.amount AS transaction_amount,
			payees.name AS payee_name,
			accounts.name AS account_name,
			categories.name AS category_name,
			`+readableDocument+` AS readable
		 `+documentSearchJoins+`
		 WHERE `+where+`
		 ORDER BY transactions.date DESC, transaction_documents.created_at DESC, transaction_documents.id DESC
		 LIMIT $`+strconv.Itoa(len(pageArgs)-1)+` OFFSET $`+strconv.Itoa(len(pageArgs)),
		pageArgs...,
	)
	if err != nil {
		return model.DocumentLibraryResponse{}, err
	}
	hasMore := len(items) > limit
	if hasMore {
		items = items[:limit]
	}

	return model.DocumentLibraryResponse{
		Data:    items,
		Total:   total,
		HasMore: hasMore,
	}, nil
}

func (r *transactionDocumentRepo) Create(
	ctx context.Context,
	doc model.TransactionDocument,
) (*model.TransactionDocument, error) {
	user, _ := utils.UserIDFromContext(ctx)
	return queryOne(ctx, r, byName[model.TransactionDocument],
		`INSERT INTO transaction_documents (
			budget_id, transaction_id, file_name, mime_type, size_bytes, storage_path,uploaded_by
		) VALUES ($1, $2, $3, $4, $5, $6,NULLIF($7::uuid,'00000000-0000-0000-0000-000000000000'))
		RETURNING `+transactionDocumentColumns,
		doc.BudgetID, doc.TransactionID, doc.FileName, doc.MimeType, doc.SizeBytes, doc.StoragePath, user)
}

func (r *transactionDocumentRepo) DeleteById(ctx context.Context, budgetId uuid.UUID, id uuid.UUID) error {
	return r.execOne(ctx, notFoundError("Document"),
		// what was read off it goes too
		`WITH gone AS (UPDATE transaction_documents SET
			deleted = TRUE,
			updated_at = NOW()
		 WHERE budget_id = $1 AND id = $2 AND deleted = FALSE`+visibleDocument(3)+` RETURNING id),
		 unread AS (DELETE FROM receipt_reads USING gone
		 WHERE receipt_reads.budget_id = $1 AND receipt_reads.document_ids @> ARRAY[gone.id]),
		 forgotten AS (DELETE FROM receipt_uploads USING gone
		 WHERE receipt_uploads.budget_id = $1 AND receipt_uploads.document_id = gone.id)
		 SELECT id FROM gone`,
		append([]any{budgetId, id}, documentReaders(ctx)...)...,
	)
}
