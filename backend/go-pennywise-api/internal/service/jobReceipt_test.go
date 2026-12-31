package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

type fakeOutcomes struct {
	repository.ReceiptUploadRepository
	found []model.ReceiptUploadOutcome
}

func (f fakeOutcomes) Outcomes(context.Context, uuid.UUID, []uuid.UUID) ([]model.ReceiptUploadOutcome, error) {
	return f.found, nil
}

type fakeAskers struct {
	repository.ReceiptReadRepository
	by map[uuid.UUID]uuid.UUID
}

func (f fakeAskers) AskedBy(context.Context, uuid.UUID, []uuid.UUID) (map[uuid.UUID]uuid.UUID, error) {
	return f.by, nil
}

// A receipt job says what became of the receipt, and only whoever added it
// sees the job's error, history and data.
func TestReceiptJobs(t *testing.T) {
	budget, upload, txn, other, items := uuid.New(), uuid.New(), uuid.New(), uuid.New(), 12
	ctx := ownerAccessContext(budget)
	me := access(ctx).user
	for name, tt := range map[string]struct {
		outcome *model.ReceiptUploadOutcome
		want    JobReceipt
		mine    bool
	}{
		"added": {
			&model.ReceiptUploadOutcome{UploadedBy: me, TransactionID: &txn, Items: &items},
			JobReceipt{Status: JobReceiptAdded, TransactionID: &txn, Items: &items, Payment: &JobPayment{"Mart", 255}}, true,
		},
		"matched": {
			&model.ReceiptUploadOutcome{UploadedBy: me, TransactionID: &txn, Matched: true},
			JobReceipt{Status: JobReceiptMatched, TransactionID: &txn, Payment: &JobPayment{"Mart", 255}}, true,
		},
		"waiting": {
			&model.ReceiptUploadOutcome{UploadedBy: me, Problem: "The date couldn't be read."},
			JobReceipt{Status: JobReceiptWaiting, Problem: "The date couldn't be read."}, true,
		},
		"its transaction deleted": {
			&model.ReceiptUploadOutcome{UploadedBy: me, TransactionID: &txn, Deleted: true},
			JobReceipt{Status: JobReceiptDeleted}, true,
		},
		"someone else's": {
			&model.ReceiptUploadOutcome{UploadedBy: other, Problem: "secret", TransactionID: &txn, Items: &items},
			JobReceipt{Status: JobReceiptPrivate}, false,
		},
		"removed": {nil, JobReceipt{Status: JobReceiptRemoved}, false},
	} {
		t.Run(name, func(t *testing.T) {
			payload, err := json.Marshal(model.ReceiptSavePayload{UploadID: upload})
			require.NoError(t, err)
			j := &job.Job{ID: uuid.New(), Type: model.JobTypeReceiptSave, BudgetID: &budget, Status: job.DeadJobStatus, LastError: "why", Payload: payload}
			var found []model.ReceiptUploadOutcome
			if tt.outcome != nil {
				tt.outcome.ID = upload
				found = append(found, *tt.outcome)
			}
			svc := NewJobs(JobDeps{Store: &fakeJobStore{jobs: map[uuid.UUID]*job.Job{j.ID: j}}, Connections: fakeConnections{},
				Uploads: fakeOutcomes{found: found}, Reads: fakeAskers{},
				Transactions: fakePayments{txn: model.Transaction{ID: txn, PayeeName: new("Mart"), Amount: -255}}}).Queries

			list, err := svc.List(ctx, JobListInput{})
			require.NoError(t, err)
			got := list.Trees[0].Jobs[0]
			require.Equal(t, tt.want, *got.Receipt)
			detail, err := svc.Get(ctx, j.ID)
			require.NoError(t, err)
			require.Equal(t, tt.want, *detail.Receipt)
			for _, s := range []JobSummary{got, detail.JobSummary} {
				require.Equal(t, !tt.mine, s.Private)
				require.Equal(t, tt.mine, s.LastError != "")
			}
			require.Equal(t, tt.mine, detail.Payload != nil)
		})
	}
}

type fakePayments struct {
	repository.TransactionRepository
	txn model.Transaction
}

func (f fakePayments) GetAllNormalized(context.Context, uuid.UUID, *model.TransactionFilter) (model.PaginatedResponse[model.Transaction], error) {
	return model.PaginatedResponse[model.Transaction]{Data: []model.Transaction{f.txn}}, nil
}

func TestReceiptJobOnAPayment(t *testing.T) {
	budget, txn := uuid.New(), uuid.New()
	ctx := ownerAccessContext(budget)
	payload, err := json.Marshal(model.ReceiptReadPayload{TransactionID: txn, DocumentIDs: []uuid.UUID{uuid.New()}})
	require.NoError(t, err)
	j := &job.Job{ID: uuid.New(), Type: model.JobTypeReceiptRead, BudgetID: &budget, Status: job.SucceededJobStatus, Payload: payload, Result: []byte(`{"items":3}`)}
	for asker, items := range map[uuid.UUID]*int{access(ctx).user: new(3), uuid.New(): nil} {
		svc := NewJobs(JobDeps{Store: &fakeJobStore{jobs: map[uuid.UUID]*job.Job{j.ID: j}}, Connections: fakeConnections{},
			Uploads: fakeOutcomes{}, Reads: fakeAskers{by: map[uuid.UUID]uuid.UUID{j.ID: asker}},
			Transactions: fakePayments{txn: model.Transaction{ID: txn, PayeeName: new("Mart"), Amount: -255}}}).Queries
		detail, err := svc.Get(ctx, j.ID)
		require.NoError(t, err)
		require.Equal(t, JobReceipt{Status: JobReceiptAttached, TransactionID: &txn, Items: items, Payment: &JobPayment{"Mart", 255}}, *detail.Receipt)
		require.Equal(t, items == nil, detail.Private)
	}
}
