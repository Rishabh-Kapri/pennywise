package postgres

import (
	"context"
	"errors"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type receiptUploadRepo struct{ BaseRepository }

func NewReceiptUploadRepository(pool *pgxpool.Pool) repository.ReceiptUploadRepository {
	return &receiptUploadRepo{BaseRepository: NewBaseRepository(pool)}
}

const receiptUploadColumns = `u.id,u.budget_id,u.account_id,u.uploaded_by,u.mime_type,u.size_bytes,u.storage_path,u.content_hash,
 u.job_id,u.receipt,u.problem,u.transaction_id,u.document_id,u.matched,u.hidden,u.requested_at,u.created_at`

// receiptUploadLive leaves out bills whose transaction was deleted.
const receiptUploadLive = ` AND NOT EXISTS (SELECT 1 FROM transactions t WHERE t.id=u.transaction_id AND t.deleted)`

func scanReceiptUpload(row pgx.Row) (*model.ReceiptUpload, error) {
	var u model.ReceiptUpload
	err := row.Scan(&u.ID, &u.BudgetID, &u.AccountID, &u.UploadedBy, &u.MimeType, &u.SizeBytes, &u.StoragePath, &u.ContentHash,
		&u.JobID, &u.Receipt, &u.Problem, &u.TransactionID, &u.DocumentID, &u.Matched, &u.Hidden, &u.RequestedAt, &u.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, notFoundError("Bill")
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (r *receiptUploadRepo) Create(ctx context.Context, u model.ReceiptUpload) (*model.ReceiptUpload, error) {
	return scanReceiptUpload(r.Executor(ctx).QueryRow(ctx, `INSERT INTO receipt_uploads AS u
 (id,budget_id,account_id,uploaded_by,mime_type,size_bytes,storage_path,content_hash,job_id)
 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING `+receiptUploadColumns,
		u.ID, u.BudgetID, u.AccountID, u.UploadedBy, u.MimeType, u.SizeBytes, u.StoragePath, u.ContentHash, u.JobID))
}

func (r *receiptUploadRepo) Get(ctx context.Context, budgetID, id uuid.UUID) (*model.ReceiptUpload, error) {
	return scanReceiptUpload(r.Executor(ctx).QueryRow(ctx,
		`SELECT `+receiptUploadColumns+` FROM receipt_uploads u WHERE u.budget_id=$1 AND u.id=$2`, budgetID, id))
}

func (r *receiptUploadRepo) Lock(ctx context.Context, budgetID, id uuid.UUID) (*model.ReceiptUpload, error) {
	return scanReceiptUpload(r.Executor(ctx).QueryRow(ctx,
		`SELECT `+receiptUploadColumns+` FROM receipt_uploads u WHERE u.budget_id=$1 AND u.id=$2 FOR UPDATE`, budgetID, id))
}

func (r *receiptUploadRepo) Open(ctx context.Context, budgetID, user uuid.UUID) ([]model.ReceiptUpload, error) {
	rows, err := r.Executor(ctx).Query(ctx, `SELECT `+receiptUploadColumns+` FROM receipt_uploads u
 WHERE u.budget_id=$1 AND u.uploaded_by=$2 AND NOT u.hidden`+receiptUploadLive+` ORDER BY u.created_at DESC LIMIT 50`, budgetID, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []model.ReceiptUpload{}
	for rows.Next() {
		u, err := scanReceiptUpload(rows)
		if err != nil {
			return nil, err
		}
		found = append(found, *u)
	}
	return found, rows.Err()
}

func (r *receiptUploadRepo) SameFile(ctx context.Context, budgetID uuid.UUID, hash string) (*model.ReceiptUpload, error) {
	u, err := scanReceiptUpload(r.Executor(ctx).QueryRow(ctx, `SELECT `+receiptUploadColumns+` FROM receipt_uploads u
 WHERE u.budget_id=$1 AND u.content_hash=$2`+receiptUploadLive+` ORDER BY u.created_at DESC LIMIT 1`, budgetID, hash))
	if errors.Is(err, repository.ErrNotFound) {
		return nil, nil
	}
	return u, err
}

func (r *receiptUploadRepo) Start(ctx context.Context, budgetID, id, jobID uuid.UUID) error {
	_, err := r.Executor(ctx).Exec(ctx, `UPDATE receipt_uploads SET job_id=$3,receipt=NULL,problem='',requested_at=now()
 WHERE budget_id=$1 AND id=$2`, budgetID, id, jobID)
	return err
}

func (r *receiptUploadRepo) Finish(ctx context.Context, budgetID, id, jobID uuid.UUID, receipt *model.Receipt, problem string) (bool, error) {
	tag, err := r.Executor(ctx).Exec(ctx, `UPDATE receipt_uploads SET receipt=$4,problem=$5
 WHERE budget_id=$1 AND id=$2 AND job_id=$3 AND transaction_id IS NULL`, budgetID, id, jobID, receipt, problem)
	return tag.RowsAffected() > 0, err
}

func (r *receiptUploadRepo) Save(ctx context.Context, u model.ReceiptUpload) error {
	_, err := r.Executor(ctx).Exec(ctx, `UPDATE receipt_uploads SET account_id=$3,problem=$4,transaction_id=$5,document_id=$6,matched=$7,hidden=$8
 WHERE budget_id=$1 AND id=$2`, u.BudgetID, u.ID, u.AccountID, u.Problem, u.TransactionID, u.DocumentID, u.Matched, u.Hidden)
	return err
}

func (r *receiptUploadRepo) Delete(ctx context.Context, budgetID, id uuid.UUID) error {
	_, err := r.Executor(ctx).Exec(ctx, `DELETE FROM receipt_uploads WHERE budget_id=$1 AND id=$2`, budgetID, id)
	return err
}

func (r *receiptUploadRepo) Outcomes(ctx context.Context, budgetID uuid.UUID, ids []uuid.UUID) ([]model.ReceiptUploadOutcome, error) {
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

const receiptPaymentSelect = `SELECT t.id,COALESCE(p.name,''),t.date::date::text,abs(t.amount)::float8,
 EXISTS(SELECT 1 FROM transaction_documents d WHERE d.transaction_id=t.id AND NOT d.deleted AND d.mailbox='')
 FROM transactions t LEFT JOIN payees p ON p.id=t.payee_id
 WHERE t.budget_id=$1 AND NOT t.deleted `

func (r *receiptUploadRepo) Payments(
	ctx context.Context, budgetID, account uuid.UUID, amount float64, date string, days int,
) ([]model.ReceiptPayment, error) {
	rows, err := r.Executor(ctx).Query(ctx, receiptPaymentSelect+`AND t.account_id=$2 AND t.transfer_account_id IS NULL
 AND t.status<>'REJECTED' AND t.amount<0 AND abs(-t.amount-round($3::numeric,2))<=1
 AND t.date::date BETWEEN $4::date-$5::int AND $4::date+$5::int
 ORDER BY abs(-t.amount-round($3::numeric,2)),abs(t.date::date-$4::date),t.created_at LIMIT 10`, budgetID, account, amount, date, days)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var found []model.ReceiptPayment
	for rows.Next() {
		var p model.ReceiptPayment
		if err := rows.Scan(&p.ID, &p.Payee, &p.Date, &p.Amount, &p.HasDocuments); err != nil {
			return nil, err
		}
		found = append(found, p)
	}
	return found, rows.Err()
}

func (r *receiptUploadRepo) Payment(ctx context.Context, budgetID, transactionID uuid.UUID) (*model.ReceiptPayment, error) {
	var p model.ReceiptPayment
	err := r.Executor(ctx).QueryRow(ctx, receiptPaymentSelect+`AND t.id=$2`, budgetID, transactionID).
		Scan(&p.ID, &p.Payee, &p.Date, &p.Amount, &p.HasDocuments)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}
