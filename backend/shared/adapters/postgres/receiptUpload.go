package postgres

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type receiptUploadRepo struct {
	receiptUploadStore
	receiptPaymentFinder
}

type receiptUploadStore struct{ BaseRepository }

func NewReceiptUploadRepository(pool *pgxpool.Pool) repository.ReceiptUploadRepository {
	base := NewBaseRepository(pool)
	return &receiptUploadRepo{receiptUploadStore{base}, receiptPaymentFinder{base}}
}

const receiptUploadColumns = `u.id,u.budget_id,u.account_id,u.uploaded_by,u.mime_type,u.size_bytes,u.storage_path,u.content_hash,
 u.job_id,u.receipt,u.problem,u.transaction_id,u.document_id,u.matched,u.hidden,u.requested_at,u.created_at`

// receiptUploadLive leaves out bills whose transaction was deleted.
const receiptUploadLive = ` AND NOT EXISTS (SELECT 1 FROM transactions t WHERE t.id=u.transaction_id AND t.deleted)`

func (r *receiptUploadStore) one(ctx context.Context, missing error, sql string, args ...any) (*model.ReceiptUpload, error) {
	u, err := queryOne(ctx, r, byName[model.ReceiptUpload], sql, args...)
	return u, orNotFound(err, missing)
}

func (r *receiptUploadStore) Create(ctx context.Context, u model.ReceiptUpload) (*model.ReceiptUpload, error) {
	return r.one(ctx, notFoundError("Bill"), `INSERT INTO receipt_uploads AS u
 (id,budget_id,account_id,uploaded_by,mime_type,size_bytes,storage_path,content_hash,job_id)
 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING `+receiptUploadColumns,
		u.ID, u.BudgetID, u.AccountID, u.UploadedBy, u.MimeType, u.SizeBytes, u.StoragePath, u.ContentHash, u.JobID)
}

func (r *receiptUploadStore) Get(ctx context.Context, budgetID, id uuid.UUID) (*model.ReceiptUpload, error) {
	return r.one(ctx, notFoundError("Bill"),
		`SELECT `+receiptUploadColumns+` FROM receipt_uploads u WHERE u.budget_id=$1 AND u.id=$2`, budgetID, id)
}

func (r *receiptUploadStore) Lock(ctx context.Context, budgetID, id uuid.UUID) (*model.ReceiptUpload, error) {
	return r.one(ctx, notFoundError("Bill"),
		`SELECT `+receiptUploadColumns+` FROM receipt_uploads u WHERE u.budget_id=$1 AND u.id=$2 FOR UPDATE`, budgetID, id)
}

func (r *receiptUploadStore) Open(ctx context.Context, budgetID, user uuid.UUID) ([]model.ReceiptUpload, error) {
	return queryList(ctx, r, byName[model.ReceiptUpload], `SELECT `+receiptUploadColumns+` FROM receipt_uploads u
 WHERE u.budget_id=$1 AND u.uploaded_by=$2 AND NOT u.hidden`+receiptUploadLive+` ORDER BY u.created_at DESC LIMIT 50`, budgetID, user)
}

func (r *receiptUploadStore) SameFile(ctx context.Context, budgetID uuid.UUID, hash string) (*model.ReceiptUpload, error) {
	return r.one(ctx, nil, `SELECT `+receiptUploadColumns+` FROM receipt_uploads u
 WHERE u.budget_id=$1 AND u.content_hash=$2`+receiptUploadLive+` ORDER BY u.created_at DESC LIMIT 1`, budgetID, hash)
}

func (r *receiptUploadStore) Start(ctx context.Context, budgetID, id, jobID uuid.UUID) error {
	return r.exec(ctx, `UPDATE receipt_uploads SET job_id=$3,receipt=NULL,problem='',requested_at=now()
 WHERE budget_id=$1 AND id=$2`, budgetID, id, jobID)
}

func (r *receiptUploadStore) Finish(ctx context.Context, budgetID, id, jobID uuid.UUID, receipt *model.Receipt, problem string) (bool, error) {
	return r.execChanged(ctx, `UPDATE receipt_uploads SET receipt=$4,problem=$5
 WHERE budget_id=$1 AND id=$2 AND job_id=$3 AND transaction_id IS NULL`, budgetID, id, jobID, receipt, problem)
}

func (r *receiptUploadStore) Save(ctx context.Context, u model.ReceiptUpload) error {
	return r.exec(ctx, `UPDATE receipt_uploads SET account_id=$3,problem=$4,transaction_id=$5,document_id=$6,matched=$7,hidden=$8
 WHERE budget_id=$1 AND id=$2`, u.BudgetID, u.ID, u.AccountID, u.Problem, u.TransactionID, u.DocumentID, u.Matched, u.Hidden)
}

func (r *receiptUploadStore) Delete(ctx context.Context, budgetID, id uuid.UUID) error {
	return r.exec(ctx, `DELETE FROM receipt_uploads WHERE budget_id=$1 AND id=$2`, budgetID, id)
}

func (r *receiptUploadStore) Outcomes(ctx context.Context, budgetID uuid.UUID, ids []uuid.UUID) ([]model.ReceiptUploadOutcome, error) {
	rows, err := r.Executor(ctx).Query(ctx, `SELECT u.id,u.uploaded_by,u.problem,u.matched,
 CASE WHEN jsonb_typeof(u.receipt->'items')='array' THEN jsonb_array_length(u.receipt->'items') END,
 u.transaction_id,COALESCE(t.deleted,false)
 FROM receipt_uploads u LEFT JOIN transactions t ON t.id=u.transaction_id
 WHERE u.budget_id=$1 AND u.id=ANY($2)`, budgetID, ids)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[model.ReceiptUploadOutcome])
}

// receiptPaymentFinder finds the payments a bill may belong to.
type receiptPaymentFinder struct{ BaseRepository }

const receiptPaymentSelect = `SELECT t.id,COALESCE(p.name,'') AS payee,t.date::date::text AS date,abs(t.amount)::float8 AS amount,
 EXISTS(SELECT 1 FROM transaction_documents d WHERE d.transaction_id=t.id AND NOT d.deleted AND d.mailbox='') AS has_documents
 FROM transactions t LEFT JOIN payees p ON p.id=t.payee_id
 WHERE t.budget_id=$1 AND NOT t.deleted `

func (r *receiptPaymentFinder) Payments(
	ctx context.Context, budgetID, account uuid.UUID, amount float64, date string, days int,
) ([]model.ReceiptPayment, error) {
	return queryAll(ctx, r, byName[model.ReceiptPayment], receiptPaymentSelect+`AND t.account_id=$2 AND t.transfer_account_id IS NULL
 AND t.status IS DISTINCT FROM 'REJECTED' AND t.amount<0 AND abs(-t.amount-round($3::numeric,2))<=1
 AND t.date::date BETWEEN $4::date-$5::int AND $4::date+$5::int
 ORDER BY abs(-t.amount-round($3::numeric,2)),abs(t.date::date-$4::date),t.created_at LIMIT 10`, budgetID, account, amount, date, days)
}

func (r *receiptPaymentFinder) Payment(ctx context.Context, budgetID, transactionID uuid.UUID) (*model.ReceiptPayment, error) {
	p, err := queryOne(ctx, r, byName[model.ReceiptPayment], receiptPaymentSelect+`AND t.id=$2`, budgetID, transactionID)
	return p, orNotFound(err, nil)
}
