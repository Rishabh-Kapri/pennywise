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

type receiptReadRepo struct{ BaseRepository }

func NewReceiptReadRepository(pool *pgxpool.Pool) repository.ReceiptReadRepository {
	return &receiptReadRepo{BaseRepository: NewBaseRepository(pool)}
}

func (r *receiptReadRepo) Get(ctx context.Context, budgetID, transactionID uuid.UUID) (*model.ReceiptRead, error) {
	read := model.ReceiptRead{TransactionID: transactionID}
	err := r.Executor(ctx).QueryRow(ctx, `SELECT document_ids,requested_by,receipt,coalesce(error,''),requested_at
 FROM receipt_reads WHERE budget_id=$1 AND transaction_id=$2`, budgetID, transactionID).
		Scan(&read.DocumentIDs, &read.RequestedBy, &read.Receipt, &read.Error, &read.RequestedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &read, nil
}

func (r *receiptReadRepo) Start(ctx context.Context, budgetID uuid.UUID, read model.ReceiptRead, jobID uuid.UUID) error {
	_, err := r.Executor(ctx).Exec(ctx, `INSERT INTO receipt_reads (transaction_id,budget_id,document_ids,requested_by,job_id) VALUES ($2,$1,$3,$4,$5)
 ON CONFLICT (transaction_id) DO UPDATE SET document_ids=excluded.document_ids,requested_by=excluded.requested_by,job_id=excluded.job_id,receipt=NULL,error=NULL,requested_at=now()`,
		budgetID, read.TransactionID, read.DocumentIDs, read.RequestedBy, jobID)
	return err
}

func (r *receiptReadRepo) Finish(ctx context.Context, budgetID, transactionID, jobID uuid.UUID, receipt *model.Receipt, problem string) error {
	_, err := r.Executor(ctx).Exec(ctx, `UPDATE receipt_reads SET receipt=$4,error=NULLIF($5,'')
 WHERE budget_id=$1 AND transaction_id=$2 AND job_id=$3`, budgetID, transactionID, jobID, receipt, problem)
	return err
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
