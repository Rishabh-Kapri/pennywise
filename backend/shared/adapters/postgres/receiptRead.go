package postgres

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/receipt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type receiptReadRepo struct{ BaseRepository }

func NewReceiptReadRepository(pool *pgxpool.Pool) repository.ReceiptReadRepository {
	return &receiptReadRepo{BaseRepository: NewBaseRepository(pool)}
}

const receiptReadColumns = `SELECT r.transaction_id,r.document_ids,r.requested_by,r.receipt,coalesce(r.error,'') AS error,r.requested_at,
 r.job_id,coalesce(j.status::text,'') AS job_status,coalesce(j.attempt,0) AS attempts,
 coalesce((j.payload->'model'->>'ignorePrivacy')::boolean,FALSE) AS privacy_ignored FROM receipt_reads r LEFT JOIN jobs j ON j.id=r.job_id`

// visibleReading limits receipt_reads r to those whose documents the caller can
// all open. Its arguments are documentReaders, from arg on.
func visibleReading(arg int) string {
	return ` AND NOT EXISTS (SELECT 1 FROM unnest(r.document_ids) d WHERE NOT EXISTS (
 SELECT 1 FROM transaction_documents WHERE transaction_documents.id=d AND transaction_documents.deleted=FALSE` + visibleDocument(arg) + `))`
}

// readableDocument is a file that can be read as a receipt. A bill's PDF may
// only be read by a model the owner allowed for bills, HEIC by none.
const readableDocument = `(transaction_documents.mailbox='' AND transaction_documents.mime_type<>'image/heic'
 AND transactions.amount<0 AND transactions.transfer_account_id IS NULL)`

func (r *receiptReadRepo) Library(ctx context.Context, budgetID uuid.UUID, transactionIDs []uuid.UUID) ([]model.ReceiptRead, error) {
	return queryAll(ctx, r, byName[model.ReceiptRead], receiptReadColumns+` WHERE r.budget_id=$1 AND r.transaction_id=ANY($2)`+visibleReading(3),
		append([]any{budgetID, transactionIDs}, documentReaders(ctx)...)...)
}

func (r *receiptReadRepo) Calls(ctx context.Context, budgetID uuid.UUID, jobIDs []uuid.UUID) ([]model.ReadingCall, error) {
	// A row is written when its call ends.
	return queryAll(ctx, r, byName[model.ReadingCall], `SELECT j.id AS job_id,u.purpose,u.provider,u.model,
 (u.provider<>'ollama' OR u.model LIKE '%cloud') AS cloud,u.status,u.latency_ms,u.input_tokens,u.output_tokens,u.cost_micros,
 coalesce(u.stop_reason,'') AS stop_reason,coalesce(u.error,'') AS error,u.created_at-make_interval(secs=>u.latency_ms/1000.0) AS started_at
 FROM jobs j JOIN llm_usage u ON u.agent_run_id=j.agent_run_id
 WHERE j.budget_id=$1 AND u.budget_id=$1 AND j.id=ANY($2) ORDER BY u.created_at,u.id`, budgetID, jobIDs)
}

func (r *receiptReadRepo) Purchases(ctx context.Context, budgetID, userID uuid.UUID, transactionIDs []uuid.UUID) ([]model.PurchaseRecord, error) {
	return queryAll(ctx, r, byName[model.PurchaseRecord], `SELECT t.id AS transaction_id,coalesce(p.name,'') AS payee,
 ARRAY(SELECT c.name FROM categories c WHERE c.id=t.category_id AND t.category_parts IS NULL
  OR c.id IN (SELECT (part->>'categoryId')::uuid FROM jsonb_array_elements(t.category_parts) part) ORDER BY c.name) AS categories,
 coalesce((SELECT jsonb_agg(jsonb_build_object('name',item->>'name','what',item->>'what','category',c.name) ORDER BY line)
  FROM jsonb_path_query(r.receipt,'$.items[*] ? (@.amount > 0)') WITH ORDINALITY read(item,line)
  LEFT JOIN categories c ON c.id=(item->>'categoryId')::uuid),'[]') AS items
 FROM receipt_reads r JOIN transactions t ON t.id=r.transaction_id LEFT JOIN payees p ON p.id=t.payee_id
 WHERE r.budget_id=$1 AND r.requested_by=$2 AND r.transaction_id=ANY($3) AND NOT t.deleted`, budgetID, userID, transactionIDs)
}

func (r *receiptReadRepo) Unread(ctx context.Context, budgetID uuid.UUID) ([]uuid.UUID, error) {
	return queryAll(ctx, r, pgx.RowTo[uuid.UUID], `SELECT transactions.id FROM transactions
 JOIN transaction_documents ON transaction_documents.transaction_id=transactions.id AND transaction_documents.deleted=FALSE
 WHERE transactions.budget_id=$1 AND transactions.deleted=FALSE AND transactions.status<>'REJECTED'
  AND transaction_documents.mailbox=''`+visibleDocument(4)+`
  AND NOT EXISTS (SELECT 1 FROM receipt_reads r WHERE r.transaction_id=transactions.id)
 GROUP BY transactions.id HAVING bool_and`+readableDocument+` AND count(*)<=$2 AND sum(transaction_documents.size_bytes)<=$3
 ORDER BY transactions.date DESC,transactions.id`,
		append([]any{budgetID, receipt.MaxPages, receipt.MaxBytes}, documentReaders(ctx)...)...)
}

func (r *receiptReadRepo) Automatic(ctx context.Context, budgetID uuid.UUID) (on, hasModel bool, err error) {
	err = r.Executor(ctx).QueryRow(ctx, `SELECT b.read_receipts,EXISTS (SELECT 1 FROM user_llm_models m JOIN user_llm_providers p ON p.id=m.provider_id
  WHERE m.user_id=b.user_id AND m.kind='chat' AND m.enabled AND p.enabled)
 FROM budgets b WHERE b.id=$1`, budgetID).Scan(&on, &hasModel)
	return on, hasModel, err
}

func (r *receiptReadRepo) SetAutomatic(ctx context.Context, budgetID uuid.UUID, on bool) error {
	return r.execOne(ctx, notFoundError("budget"), `UPDATE budgets SET read_receipts=$2,updated_at=now() WHERE id=$1 AND deleted=FALSE`, budgetID, on)
}

func (r *receiptReadRepo) Drop(ctx context.Context, budgetID, transactionID, jobID uuid.UUID) error {
	return r.exec(ctx, `DELETE FROM receipt_reads WHERE budget_id=$1 AND transaction_id=$2 AND job_id=$3`, budgetID, transactionID, jobID)
}

func (r *receiptReadRepo) Get(ctx context.Context, budgetID, transactionID uuid.UUID) (*model.ReceiptRead, error) {
	read, err := queryOne(ctx, r, byName[model.ReceiptRead], receiptReadColumns+` WHERE r.budget_id=$1 AND r.transaction_id=$2`, budgetID, transactionID)
	return read, orNotFound(err, nil)
}

func (r *receiptReadRepo) Start(ctx context.Context, budgetID uuid.UUID, read model.ReceiptRead, jobID uuid.UUID) error {
	return r.exec(ctx, `INSERT INTO receipt_reads (transaction_id,budget_id,document_ids,requested_by,job_id) VALUES ($2,$1,$3,$4,$5)
 ON CONFLICT (transaction_id) DO UPDATE SET document_ids=excluded.document_ids,requested_by=excluded.requested_by,job_id=excluded.job_id,receipt=NULL,error=NULL,requested_at=now()`,
		budgetID, read.TransactionID, read.DocumentIDs, read.RequestedBy, jobID)
}

func (r *receiptReadRepo) Finish(ctx context.Context, budgetID, transactionID, jobID uuid.UUID, receipt *model.Receipt, problem string) error {
	return r.exec(ctx, `UPDATE receipt_reads SET receipt=$4,error=NULLIF($5,'')
 WHERE budget_id=$1 AND transaction_id=$2 AND job_id=$3`, budgetID, transactionID, jobID, receipt, problem)
}

func (r *receiptReadRepo) Place(ctx context.Context, budgetID, transactionID uuid.UUID, line int, name string, categoryID, by uuid.UUID) error {
	tag, err := r.Executor(ctx).Exec(ctx, `UPDATE receipt_reads SET receipt=jsonb_set(receipt,ARRAY['items',($3::int-1)::text],
  (receipt->'items'->($3::int-1))-'ask'||jsonb_build_object('categoryId',$5::text,'chosenBy',$6::text))
 WHERE budget_id=$1 AND transaction_id=$2 AND $3::int>0 AND receipt->'items'->($3::int-1)->>'name'=$4`,
		budgetID, transactionID, line, name, categoryID, by)
	if err == nil && tag.RowsAffected() == 0 {
		return notFoundError("receipt item")
	}
	return err
}

func (r *receiptReadRepo) AskedBy(ctx context.Context, budgetID uuid.UUID, jobIDs []uuid.UUID) (map[uuid.UUID]uuid.UUID, error) {
	rows, err := r.Executor(ctx).Query(ctx, `SELECT job_id,requested_by FROM receipt_reads
 WHERE budget_id=$1 AND job_id=ANY($2)`, budgetID, jobIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	asked := map[uuid.UUID]uuid.UUID{}
	for rows.Next() {
		var jobID, user uuid.UUID
		if err := rows.Scan(&jobID, &user); err != nil {
			return nil, err
		}
		asked[jobID] = user
	}
	return asked, rows.Err()
}
