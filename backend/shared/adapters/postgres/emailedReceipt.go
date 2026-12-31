package postgres

import (
	"context"
	"strconv"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

type emailedReceiptRepo struct{ BaseRepository }

func NewEmailedReceiptRepository(pool *pgxpool.Pool) repository.EmailedReceiptRepository {
	return &emailedReceiptRepo{BaseRepository: NewBaseRepository(pool)}
}

const emailedReceiptSelect = `SELECT id,mailbox,owner,receipt,party,amount::float8 AS amount,bought_on::text AS bought_on,
 size_bytes,storage_path,source_key,settled_at IS NOT NULL AS settled FROM emailed_receipts WHERE budget_id=$1 `

// emailedReceiptWaiting leaves out the ones whose payment never came.
var emailedReceiptWaiting = `settled_at IS NULL AND bought_on>current_date-` + strconv.Itoa(model.EmailedReceiptWaitDays)

// emailedReceiptMime tells the text of an email from the PDF of an emailed bill.
const emailedReceiptMime = "text/plain"

func (r *emailedReceiptRepo) Find(ctx context.Context, budgetID uuid.UUID, sourceKey string) (*model.EmailedReceipt, error) {
	found, err := queryOne(ctx, r, byName[model.EmailedReceipt], emailedReceiptSelect+`AND source_key=$2`, budgetID, sourceKey)
	return found, orNotFound(err, nil)
}

func (r *emailedReceiptRepo) Add(ctx context.Context, budgetID uuid.UUID, e model.EmailedReceipt) (bool, error) {
	return r.execChanged(ctx, `INSERT INTO emailed_receipts(id,budget_id,source_key,mailbox,owner,receipt,party,amount,bought_on,size_bytes,storage_path)
 VALUES ($1,$2,$3,$4,$5,$6,$7,$8::numeric,$9::text::date,$10,$11) ON CONFLICT (budget_id,source_key) DO NOTHING`,
		e.ID, budgetID, e.SourceKey, e.Mailbox, e.Owner, e.Receipt, e.Party, e.Amount, e.BoughtOn, e.SizeBytes, e.StoragePath)
}

func (r *emailedReceiptRepo) Reread(ctx context.Context, budgetID uuid.UUID, e model.EmailedReceipt) error {
	return r.exec(ctx, `UPDATE emailed_receipts SET receipt=$3,party=$4,amount=$5::numeric,bought_on=$6::text::date
 WHERE budget_id=$1 AND source_key=$2 AND settled_at IS NULL`, budgetID, e.SourceKey, e.Receipt, e.Party, e.Amount, e.BoughtOn)
}

func (r *emailedReceiptRepo) Waiting(ctx context.Context, budgetID uuid.UUID) ([]model.EmailedReceipt, error) {
	return queryList(ctx, r, byName[model.EmailedReceipt],
		emailedReceiptSelect+`AND `+emailedReceiptWaiting+` ORDER BY bought_on DESC,created_at DESC,id`, budgetID)
}

func (r *emailedReceiptRepo) Lock(ctx context.Context, budgetID, id uuid.UUID) (*model.EmailedReceipt, error) {
	found, err := queryOne(ctx, r, byName[model.EmailedReceipt], emailedReceiptSelect+`AND id=$2 AND settled_at IS NULL FOR UPDATE`, budgetID, id)
	return found, orNotFound(err, notFoundError("Receipt"))
}

func (r *emailedReceiptRepo) Payments(ctx context.Context, budgetID uuid.UUID, e model.EmailedReceipt) ([]model.EmailedReceiptPayment, error) {
	return queryList(ctx, r, byName[model.EmailedReceiptPayment], `SELECT * FROM (
 SELECT t.id,COALESCE(p.name,'') AS payee,t.date::date::text AS date,abs(t.amount)::float8 AS amount,
  EXISTS (SELECT FROM transaction_documents d WHERE d.transaction_id=t.id AND NOT d.deleted) AS has_documents,
  (p.name IS NOT NULL AND `+soundsLike("p.name", "$2::text")+`
   OR EXISTS (SELECT FROM transaction_sources s WHERE s.transaction_id=t.id AND s.budget_id=t.budget_id AND s.merchant<>'' AND `+soundsLike("s.merchant", "$2::text")+`)) AS named,
  abs(t.date::date-$4::text::date) AS days
 FROM transactions t LEFT JOIN payees p ON p.id=t.payee_id
 WHERE t.budget_id=$1 AND NOT t.deleted AND t.transfer_account_id IS NULL AND t.status IS DISTINCT FROM 'REJECTED'
  AND t.amount<0 AND abs(-t.amount-$3::numeric)<=1 AND t.date::date BETWEEN $4::text::date-30 AND $4::text::date+4
  AND NOT EXISTS (SELECT FROM emailed_receipts o WHERE o.transaction_id=t.id)
 ) c ORDER BY round(abs(amount-$3::numeric)::numeric,2),named DESC,days,date DESC,id LIMIT 10`, budgetID, e.Party, e.Amount, e.BoughtOn)
}

func (r *emailedReceiptRepo) Attach(ctx context.Context, budgetID uuid.UUID, e model.EmailedReceipt, transactionID uuid.UUID, fileName string) error {
	return r.InTx(ctx, func(ctx context.Context) error {
		if err := r.execOne(ctx, notFoundError("Payment"), `INSERT INTO transaction_documents
 (id,budget_id,transaction_id,file_name,mime_type,size_bytes,storage_path,mailbox)
 SELECT $1,$2,t.id,$4,$5,$6,$7,$8 FROM transactions t WHERE t.id=$3 AND t.budget_id=$2 AND NOT t.deleted`,
			e.ID, budgetID, transactionID, fileName, emailedReceiptMime, e.SizeBytes, e.StoragePath, e.Mailbox); err != nil {
			return err
		}
		return r.exec(ctx, `UPDATE emailed_receipts SET transaction_id=$3,settled_at=now() WHERE budget_id=$1 AND id=$2`, budgetID, e.ID, transactionID)
	})
}

func (r *emailedReceiptRepo) Dismiss(ctx context.Context, budgetID, id uuid.UUID) error {
	return r.execOne(ctx, notFoundError("Receipt"),
		`UPDATE emailed_receipts SET settled_at=now() WHERE budget_id=$1 AND id=$2 AND settled_at IS NULL`, budgetID, id)
}

func (r *emailedReceiptRepo) Budgets(ctx context.Context) ([]uuid.UUID, error) {
	return queryList(ctx, r, pgx.RowTo[uuid.UUID], `SELECT DISTINCT budget_id FROM emailed_receipts WHERE `+emailedReceiptWaiting)
}
