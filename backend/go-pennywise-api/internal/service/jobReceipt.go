package service

import (
	"context"
	"encoding/json"
	"math"
	"slices"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// JobReceiptStatus is what became of a receipt job's bill, as it stands now.
type JobReceiptStatus string

const (
	JobReceiptReading JobReceiptStatus = "reading"
	JobReceiptWaiting JobReceiptStatus = "waiting" // a person has to finish it
	JobReceiptAdded   JobReceiptStatus = "added"   // became a transaction
	JobReceiptMatched JobReceiptStatus = "matched" // attached to a payment
	JobReceiptDeleted JobReceiptStatus = "deleted" // its transaction was deleted
	JobReceiptRemoved JobReceiptStatus = "removed" // discarded, or its file was deleted
	JobReceiptPrivate JobReceiptStatus = "private" // someone else's
	// JobReceiptAttached: it was on a payment already, and read for its split.
	JobReceiptAttached JobReceiptStatus = "attached"
)

// JobReceipt is what the Jobs screen says about a receipt job. It never says
// what was bought.
type JobReceipt struct {
	Status JobReceiptStatus `json:"status"`
	// Items is how many were read, nil until then.
	Items *int `json:"items,omitempty"`
	// Problem is why it waits, in words for the user.
	Problem       string     `json:"problem,omitempty"`
	TransactionID *uuid.UUID `json:"transactionId,omitempty"`
	// Payment is the one the receipt is on, to tell several apart. Nil once it
	// is deleted.
	Payment *JobPayment `json:"payment,omitempty"`
}

type JobPayment struct {
	Payee  string  `json:"payee"`
	Amount float64 `json:"amount"` // without its sign
}

// jobReceipts is what a list of jobs needs to describe its receipt jobs.
type jobReceipts struct {
	user    uuid.UUID
	uploads map[uuid.UUID]model.ReceiptUploadOutcome
	askedBy map[uuid.UUID]uuid.UUID // by job
	// payments are those that receipts are on.
	payments map[uuid.UUID]JobPayment
}

// receiptPayload reads a receipt job's payload; ok is false for other jobs.
// receipt.save's payload is the part they share.
func receiptPayload(j *job.Job) (p model.ReceiptReadPayload, ok bool) {
	if j.Type != model.JobTypeReceiptRead && j.Type != model.JobTypeReceiptSave {
		return p, false
	}
	return p, json.Unmarshal(j.Payload, &p) == nil
}

// receipts loads what became of the receipts among jobs. Nil when there are none.
func (s *JobQueries) receipts(ctx context.Context, jobs []*job.Job) (*jobReceipts, error) {
	if s.uploads == nil || s.reads == nil {
		return nil, nil
	}
	var uploads, reads, payments []uuid.UUID
	for _, j := range jobs {
		switch p, ok := receiptPayload(j); {
		case !ok:
		case p.UploadID != nil:
			uploads = append(uploads, *p.UploadID)
		default:
			reads = append(reads, j.ID)
			payments = append(payments, p.TransactionID)
		}
	}
	if len(uploads)+len(reads) == 0 {
		return nil, nil
	}
	budgetID, err := utils.BudgetIDFromContext(ctx)
	if err != nil {
		return nil, err
	}
	found := &jobReceipts{user: access(ctx).user, uploads: map[uuid.UUID]model.ReceiptUploadOutcome{}}
	if len(uploads) > 0 {
		outcomes, err := s.uploads.Outcomes(ctx, budgetID, uploads)
		if err != nil {
			return nil, err
		}
		for _, o := range outcomes {
			found.uploads[o.ID] = o
			if o.UploadedBy == found.user && o.TransactionID != nil && !o.Deleted {
				payments = append(payments, *o.TransactionID)
			}
		}
	}
	if len(reads) > 0 {
		if found.askedBy, err = s.reads.AskedBy(ctx, budgetID, reads); err != nil {
			return nil, err
		}
	}
	if found.payments, err = s.receiptPayments(ctx, budgetID, payments); err != nil {
		return nil, err
	}
	return found, nil
}

func (s *JobQueries) receiptPayments(ctx context.Context, budgetID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]JobPayment, error) {
	found := map[uuid.UUID]JobPayment{}
	if s.payments == nil {
		return found, nil
	}
	const page = 100 // the most the list gives at once
	for chunk := range slices.Chunk(ids, page) {
		got, err := s.payments.GetAllNormalized(ctx, budgetID, &model.TransactionFilter{IDs: chunk, Limit: page})
		if err != nil {
			return nil, err
		}
		for _, t := range got.Data {
			payment := JobPayment{Amount: math.Abs(t.Amount)}
			if t.PayeeName != nil {
				payment.Payee = *t.PayeeName
			}
			found[t.ID] = payment
		}
	}
	return found, nil
}

// describe fills summary.Receipt for a receipt job. It reports whether the
// receipt is the caller's, who may then see the job in full: these jobs hold
// only IDs and counts.
func (r *jobReceipts) describe(j *job.Job, summary *JobSummary) bool {
	p, ok := receiptPayload(j)
	if r == nil || !ok {
		return false
	}
	if p.UploadID == nil {
		// The payment is the budget's, so anyone may open it.
		summary.Receipt = &JobReceipt{Status: JobReceiptAttached, TransactionID: &p.TransactionID}
		summary.Receipt.Payment = r.payment(p.TransactionID)
		if asker, ok := r.askedBy[j.ID]; !ok || asker != r.user {
			return false
		}
		summary.Receipt.Items = receiptItems(j)
		return true
	}
	u, ok := r.uploads[*p.UploadID]
	if !ok {
		summary.Receipt = &JobReceipt{Status: JobReceiptRemoved}
		return false
	}
	if u.UploadedBy != r.user {
		summary.Receipt = &JobReceipt{Status: JobReceiptPrivate}
		return false
	}
	view := &JobReceipt{Status: JobReceiptReading, Items: u.Items}
	switch {
	case u.Deleted:
		view.Status = JobReceiptDeleted
	case u.TransactionID != nil && u.Matched:
		view.Status, view.TransactionID = JobReceiptMatched, u.TransactionID
	case u.TransactionID != nil:
		view.Status, view.TransactionID = JobReceiptAdded, u.TransactionID
	case u.Problem != "":
		view.Status, view.Problem = JobReceiptWaiting, u.Problem
	}
	if view.TransactionID != nil {
		view.Payment = r.payment(*view.TransactionID)
	}
	summary.Receipt = view
	return true
}

func (r *jobReceipts) payment(id uuid.UUID) *JobPayment {
	if payment, ok := r.payments[id]; ok {
		return &payment
	}
	return nil
}

// receiptItems reads how many items a finished receipt.read found.
func receiptItems(j *job.Job) *int {
	if j.Status != job.SucceededJobStatus || len(j.Result) == 0 {
		return nil
	}
	var r struct {
		Items *int `json:"items"`
	}
	if json.Unmarshal(j.Result, &r) != nil {
		return nil
	}
	return r.Items
}
