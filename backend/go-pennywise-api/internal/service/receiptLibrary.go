package service

import (
	"context"
	"math"
	"slices"
	"time"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/receipt"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// attachedWait is how long after a file is attached its reading starts, so the
// photos of one receipt, sent one after another, are read together.
const attachedWait = 10 * time.Second

// maxCatchUp bounds how many receipts one request queues.
const maxCatchUp = 200

// ReceiptLibrary is the document library's side of reading receipts: what was
// read off each document, and reading them without being asked one by one.
type ReceiptLibrary struct {
	Receipts Receipts
	Files    *DocumentService
}

// List returns a page of documents with what was read off them.
func (s ReceiptLibrary) List(ctx context.Context, filter model.DocumentFilter) (model.DocumentLibraryResponse, error) {
	page, err := s.Files.List(ctx, filter)
	if err != nil {
		return page, err
	}
	ids := []uuid.UUID{}
	for _, d := range page.Data {
		if (d.Readable || d.EmailedReceipt) && !slices.Contains(ids, d.TransactionID) {
			ids = append(ids, d.TransactionID)
		}
	}
	if len(ids) == 0 {
		return page, nil
	}
	budgetID := utils.MustBudgetID(ctx)
	reads, err := s.Receipts.Reads.Library(ctx, budgetID, ids)
	if err != nil {
		return page, err
	}
	all, err := s.Receipts.Categories.GetAllSimplified(ctx, budgetID)
	if err != nil {
		return page, err
	}
	names := map[uuid.UUID]string{}
	for _, c := range all {
		names[c.ID] = c.Name
	}
	runs, err := s.runs(ctx, reads)
	if err != nil {
		return page, err
	}
	byPayment := map[uuid.UUID]model.ReceiptRead{}
	for _, r := range reads {
		byPayment[r.TransactionID] = r
	}
	for i := range page.Data {
		d := &page.Data[i]
		if d.Readable {
			d.Reading = &model.DocumentReading{Status: model.ReceiptNotRead}
		} else if !d.EmailedReceipt {
			continue
		}
		if read, ok := byPayment[d.TransactionID]; ok && slices.Contains(read.DocumentIDs, d.ID) {
			d.Reading = documentReading(read, math.Abs(d.TransactionAmount), names)
			d.Reading.Run = runs[d.TransactionID]
		}
	}
	return page, nil
}

// runs says how each of these payments' receipts was read, by payment.
func (s ReceiptLibrary) runs(ctx context.Context, reads []model.ReceiptRead) (map[uuid.UUID]*model.ReadingRun, error) {
	byJob, out, jobs := map[uuid.UUID]*model.ReadingRun{}, map[uuid.UUID]*model.ReadingRun{}, []uuid.UUID{}
	for _, r := range reads {
		if r.JobID != nil {
			byJob[*r.JobID] = &model.ReadingRun{RequestedAt: r.RequestedAt, Attempts: r.Attempts, PrivacyIgnored: r.PrivacyIgnored}
			jobs = append(jobs, *r.JobID)
		}
	}
	calls, err := s.Receipts.Reads.Calls(ctx, utils.MustBudgetID(ctx), jobs)
	if err != nil {
		return nil, err
	}
	owner := requireOwner(ctx) == nil
	for _, c := range calls {
		if !owner {
			c.Error = ""
		}
		if run := byJob[c.JobID]; run != nil {
			run.Calls = append(run.Calls, c)
		}
	}
	for _, r := range reads {
		if r.JobID != nil && len(byJob[*r.JobID].Calls) > 0 {
			out[r.TransactionID] = byJob[*r.JobID]
		}
	}
	return out, nil
}

func documentReading(read model.ReceiptRead, paid float64, categories map[uuid.UUID]string) *model.DocumentReading {
	status, problem := readingStatus(read)
	if status == model.ReceiptReading && read.JobStatus == "queued" {
		status = model.ReceiptQueued
	}
	out := &model.DocumentReading{Status: status, Error: problem}
	if read.Receipt == nil {
		return out
	}
	r := *read.Receipt
	out.Shop, out.Date, out.Total, out.Extras = r.Shop, r.Date, r.Total, slices.Clone(r.Extras)
	for _, i := range receipt.Included(r, paid) {
		out.Extras[i].Included = true
	}
	for _, it := range r.Items {
		item := model.ReadItem{Name: it.Name, What: it.What, Amount: it.Amount}
		if it.CategoryID != nil {
			item.Category = categories[*it.CategoryID]
		}
		out.Items = append(out.Items, item)
	}
	out.Problem = receipt.Suggest(r, paid).Problem
	return out
}

// Attached reads a payment's receipts because one was just attached. It never
// fails the upload: the receipt can still be read by hand.
func (s ReceiptLibrary) Attached(ctx context.Context, transactionID uuid.UUID) {
	if err := s.attached(ctx, transactionID); err != nil && !errs.HasCode(err, errs.CodeInvalidArgument) {
		logger.Logger(ctx).Warn("couldn't start reading an attached receipt", "transactionId", transactionID, "error", err)
	}
}

func (s ReceiptLibrary) attached(ctx context.Context, transactionID uuid.UUID) error {
	r := s.Receipts
	if r.Broker == nil {
		return nil
	}
	budgetID := utils.MustBudgetID(ctx)
	if on, hasModel, err := r.Reads.Automatic(ctx, budgetID); err != nil || !on || !hasModel {
		return err
	}
	documents, err := r.Documents.GetByTransactionId(ctx, budgetID, transactionID)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(documents, func(d model.TransactionDocument) bool { return d.MimeType == "image/heic" }) {
		return nil // no model can read it, so the pages wouldn't be complete
	}
	// Someone already moved an item on it; reading again would undo that.
	if read, err := r.Reads.Get(ctx, budgetID, transactionID); err != nil || read != nil && read.Placed() {
		return err
	}
	return r.start(ctx, transactionID, model.ReceiptAttached)
}

// Automation is the budget's choice, and how many receipts are left to read.
func (s ReceiptLibrary) Automation(ctx context.Context) (model.ReceiptAutomation, error) {
	budgetID := utils.MustBudgetID(ctx)
	on, _, err := s.Receipts.Reads.Automatic(ctx, budgetID)
	if err != nil {
		return model.ReceiptAutomation{}, err
	}
	unread, err := s.Receipts.Reads.Unread(ctx, budgetID)
	return model.ReceiptAutomation{Enabled: on, CanEdit: requireOwner(ctx) == nil, Unread: len(unread)}, err
}

func (s ReceiptLibrary) SetAutomatic(ctx context.Context, on bool) (model.ReceiptAutomation, error) {
	if err := requireOwner(ctx); err != nil {
		return model.ReceiptAutomation{}, err
	}
	if err := s.Receipts.Reads.SetAutomatic(ctx, utils.MustBudgetID(ctx), on); err != nil {
		return model.ReceiptAutomation{}, err
	}
	return s.Automation(ctx)
}

// CatchUp queues every receipt that was never read.
func (s ReceiptLibrary) CatchUp(ctx context.Context) (model.ReceiptAutomation, error) {
	unread, err := s.Receipts.Reads.Unread(ctx, utils.MustBudgetID(ctx))
	if err != nil {
		return model.ReceiptAutomation{}, err
	}
	for _, id := range unread[:min(len(unread), maxCatchUp)] {
		if err := s.Receipts.start(ctx, id, model.ReceiptCatchUp); err != nil {
			return model.ReceiptAutomation{}, err
		}
	}
	return s.Automation(ctx)
}
