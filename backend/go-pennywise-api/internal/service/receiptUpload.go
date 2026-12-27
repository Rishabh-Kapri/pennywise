package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/storage"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/photo"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/receipt"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/google/uuid"
)

const (
	// MaxReceiptPages is how many pages of one bill are read (cipher's limit).
	MaxReceiptPages = receipt.MaxPages
	// receiptMatchDays is how far apart a bill and its payment can be dated.
	receiptMatchDays = 2
	// receiptMaxAge is how old a bill may be before its date is checked by a
	// person: a misread year is likelier.
	receiptMaxAge = 365 * 24 * time.Hour
)

var errReceiptSettled = errs.New(errs.CodeJobInvalidState, "This bill has already been added.")

// ReceiptUploads takes bills added on their own. Each is read by cipher, then
// becomes a transaction waiting for approval, or joins the payment it belongs
// to. One that can't be settled safely waits for the person who added it.
type ReceiptUploads struct {
	Uploads         repository.ReceiptUploadRepository
	Reads           repository.ReceiptReadRepository
	Accounts        repository.AccountRepository
	TransactionRepo repository.TransactionRepository
	Transactions    TransactionService
	Payees          PayeeService
	Documents       DocumentService
	Store           storage.Store
	Access          *DocumentAccessPolicy
	Broker          job.Broker
	Websocket       WebsocketService
	DBTxn           repository.DBTxn
}

// ReceiptFinish is what a person says about a bill that waits: the payment it
// belongs to, or the transaction to add. No category keeps the split that was
// read.
type ReceiptFinish struct {
	TransactionID *uuid.UUID `json:"transactionId"`
	AccountID     uuid.UUID  `json:"accountId"`
	PayeeName     string     `json:"payeeName"`
	Date          string     `json:"date"`
	Amount        float64    `json:"amount"`
	CategoryID    *uuid.UUID `json:"categoryId"`
}

// Add stores a bill, one file or the photos of its pages in order, and starts
// reading it.
func (s ReceiptUploads) Add(ctx context.Context, accountID uuid.UUID, files []ScanPage) (model.ReceiptUploadView, error) {
	var none model.ReceiptUploadView
	if s.Broker == nil {
		return none, errs.New(errs.CodeJobEnqueueFailed, "reading bills needs the job queue (JOB_DRIVER)")
	}
	budgetID := utils.MustBudgetID(ctx)
	user, err := utils.UserIDFromContext(ctx)
	if err != nil {
		return none, err
	}
	if err := s.checkAccount(ctx, budgetID, accountID); err != nil {
		return none, err
	}
	data, mimeType, ext, err := receiptFile(files)
	if err != nil {
		return none, err
	}
	hash := sha256.New()
	for _, f := range files {
		hash.Write(f.Data)
	}
	upload := model.ReceiptUpload{
		ID: uuid.New(), BudgetID: budgetID, AccountID: accountID, UploadedBy: user,
		MimeType: mimeType, SizeBytes: int64(len(data)), ContentHash: hex.EncodeToString(hash.Sum(nil)),
	}
	same, err := s.Uploads.SameFile(ctx, budgetID, upload.ContentHash)
	if err != nil {
		return none, err
	}
	if same != nil {
		return none, errs.New(errs.CodeInvalidArgument, "This bill was already added on %s.", same.CreatedAt.Format("2 Jan 2006"))
	}
	upload.StoragePath, err = s.Store.Save(budgetID.String()+"/bills", upload.ID.String()+ext, bytes.NewReader(data))
	if err != nil {
		return none, errs.Wrap(errs.CodeInternalError, "error storing bill", err)
	}
	// Together, so the job can't finish before there is a row to fill.
	err = s.DBTxn.Do(ctx, func(ctx context.Context) error {
		jobID, err := s.enqueue(ctx, budgetID, upload.ID)
		if err != nil {
			return err
		}
		upload.JobID = &jobID
		created, err := s.Uploads.Create(ctx, upload)
		if err == nil {
			upload = *created
		}
		return err
	})
	if err != nil {
		s.deleteFile(ctx, upload.StoragePath)
		return none, err
	}
	return s.view(ctx, upload)
}

// receiptFile is the one file a bill is kept as: the file itself, or a PDF of
// several photos.
func receiptFile(files []ScanPage) (data []byte, mimeType, ext string, err error) {
	refuse := func(format string, args ...any) ([]byte, string, string, error) {
		return nil, "", "", errs.New(errs.CodeInvalidArgument, format, args...)
	}
	if len(files) == 0 {
		return refuse("Choose a photo or PDF of the bill.")
	}
	if len(files) > MaxReceiptPages {
		return refuse("A bill can have up to %d pages.", MaxReceiptPages)
	}
	for _, f := range files {
		if len(f.Data) == 0 {
			return refuse("%s is empty.", f.Name)
		}
		mimeType = detectMimeType(f.Data[:min(len(f.Data), 512)], f.Name)
		switch {
		case mimeType == "image/heic":
			return refuse("HEIC photos can't be read yet. Use a JPEG, PNG or PDF.")
		case allowedDocumentMimeTypes[mimeType] == "":
			return refuse("Bills can be a JPEG, PNG, WebP or PDF.")
		case len(files) > 1 && mimeType == "application/pdf":
			return refuse("Add a PDF on its own, not with other files.")
		case len(files) > 1 && mimeType == "image/webp":
			return refuse("WebP photos can only be added one at a time.")
		case int64(len(f.Data)) > MaxDocumentSizeBytes:
			return refuse("Each file can be up to %d MB.", MaxDocumentSizeBytes>>20)
		}
	}
	if len(files) == 1 {
		if mimeType != "application/pdf" && photo.TooLarge(files[0].Data) {
			return refuse("This photo is too large to read. Add a smaller one.")
		}
		return files[0].Data, mimeType, allowedDocumentMimeTypes[mimeType], nil
	}
	data, err = buildScannedPDF(files)
	if err != nil {
		return refuse("Can't assemble these photos: %v.", err)
	}
	return data, "application/pdf", ".pdf", nil
}

func (s ReceiptUploads) enqueue(ctx context.Context, budgetID, id uuid.UUID) (uuid.UUID, error) {
	body, err := json.Marshal(model.ReceiptReadPayload{UploadID: &id})
	if err != nil {
		return uuid.Nil, err
	}
	queued, err := s.Broker.Enqueue(ctx, model.JobTypeReceiptRead, body, job.WithQueue(model.QueueCipher), job.WithBudgetID(&budgetID))
	if err != nil {
		return uuid.Nil, errs.Wrap(errs.CodeJobEnqueueFailed, "error queueing "+model.JobTypeReceiptRead, err)
	}
	return queued.JobID, nil
}

// checkAccount refuses accounts whose money isn't budgeted: what a bill lists
// couldn't be given categories there.
func (s ReceiptUploads) checkAccount(ctx context.Context, budgetID, id uuid.UUID) error {
	account, err := s.Accounts.GetById(ctx, budgetID, id)
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		return err
	}
	if account == nil || err != nil || account.Deleted || account.Closed || !isBudgetAccount(account.Type) {
		return errs.New(errs.CodeInvalidArgument, "Choose the account you paid from.")
	}
	return nil
}

// List returns the caller's bills that aren't cleared, newest first.
func (s ReceiptUploads) List(ctx context.Context) ([]model.ReceiptUploadView, error) {
	user, err := utils.UserIDFromContext(ctx)
	if err != nil {
		return nil, err
	}
	uploads, err := s.Uploads.Open(ctx, utils.MustBudgetID(ctx), user)
	if err != nil {
		return nil, err
	}
	views := make([]model.ReceiptUploadView, len(uploads))
	for i, u := range uploads {
		if views[i], err = s.view(ctx, u); err != nil {
			return nil, err
		}
	}
	return views, nil
}

func (s ReceiptUploads) view(ctx context.Context, u model.ReceiptUpload) (model.ReceiptUploadView, error) {
	v := model.ReceiptUploadView{
		ID: u.ID, Status: model.ReceiptUploadReading, AccountID: u.AccountID, MimeType: u.MimeType, CreatedAt: u.CreatedAt,
	}
	if u.TransactionID != nil {
		v.Status = model.ReceiptUploadAdded
		if u.Matched {
			v.Status = model.ReceiptUploadMatched
		}
		var err error
		v.Transaction, err = s.Uploads.Payment(ctx, u.BudgetID, *u.TransactionID)
		return v, err
	}
	v.Problem = u.Problem
	if v.Problem == "" && time.Since(u.RequestedAt) > receiptWait {
		v.Problem = "Reading this bill took too long. Read it again, or fill it in yourself."
	}
	if v.Problem == "" {
		return v, nil
	}
	v.Status = model.ReceiptUploadWaiting
	draft, _ := receiptDraft(u)
	v.Draft = &draft
	var err error
	v.Payments, err = s.payments(ctx, u, draft)
	return v, err
}

// payments are the ones a bill may belong to. A bill whose date wasn't read is
// looked for around the day it was added.
func (s ReceiptUploads) payments(ctx context.Context, u model.ReceiptUpload, d model.ReceiptDraft) ([]model.ReceiptPayment, error) {
	if d.Amount <= 0 {
		return nil, nil
	}
	date := d.Date
	if date == "" {
		date = u.CreatedAt.Format(time.DateOnly)
	}
	return s.Uploads.Payments(ctx, u.BudgetID, u.AccountID, d.Amount, date, receiptMatchDays)
}

// receiptDraft is the transaction a bill asks for, and what a person has to
// fill in first ("" when nothing). It never guesses: a date that can't be right
// is left out.
func receiptDraft(u model.ReceiptUpload) (d model.ReceiptDraft, missing string) {
	if u.Receipt == nil {
		return d, "This bill couldn't be read."
	}
	r := *u.Receipt
	d.Shop, d.Amount = strings.TrimSpace(r.Shop), math.Round(r.Total*100)/100
	if d.Amount <= 0 {
		d.Amount = 0
	}
	if day, err := time.Parse(time.DateOnly, r.Date); err == nil &&
		!day.After(u.CreatedAt.Add(24*time.Hour)) && u.CreatedAt.Sub(day) < receiptMaxAge {
		d.Date = r.Date
	}
	// The items' categories: all of them when they add up, else the one most
	// was spent on. The rest can still be split from the payment's receipt.
	spent, most := map[uuid.UUID]float64{}, 0.0
	for _, it := range r.Items {
		if it.CategoryID == nil {
			continue
		}
		spent[*it.CategoryID] += it.Amount
		if spent[*it.CategoryID] > most {
			most, d.CategoryID = spent[*it.CategoryID], it.CategoryID
		}
	}
	if d.Amount == 0 && len(r.Items) == 0 {
		return d, "This doesn't look like a bill."
	}
	if problem := receipt.CurrencyProblem(r.Currency); problem != "" {
		d.Amount = 0 // do not prefill an INR form or look up matches in another currency
		return d, problem
	}
	suggested := receipt.Suggest(r, d.Amount)
	if suggested.Problem == "" && len(suggested.Parts) > 1 {
		for _, p := range suggested.Parts {
			if p.CategoryID == nil || p.Amount <= 0 {
				d.Parts = nil
				break
			}
			d.Parts = append(d.Parts, model.CategoryPart{CategoryID: *p.CategoryID, Amount: p.Amount})
		}
	}

	var blank []string
	for _, field := range []struct {
		name string
		read bool
	}{{"shop", d.Shop != ""}, {"date", d.Date != ""}, {"total", d.Amount > 0}} {
		if !field.read {
			blank = append(blank, field.name)
		}
	}
	switch n := len(blank); {
	case n == 1:
		return d, "The " + blank[0] + " couldn't be read."
	case n > 1:
		return d, "The " + strings.Join(blank[:n-1], ", ") + " and " + blank[n-1] + " couldn't be read."
	case suggested.Problem != "":
		// Items that don't add up to it are the only sign that a total was misread.
		return d, suggested.Problem + " Check the amount before you add it."
	case d.CategoryID == nil:
		return d, "None of your categories fits what was bought."
	}
	return d, ""
}

// Save settles a bill cipher has read. Safe to repeat: a bill already settled,
// by an earlier attempt or a person, is left alone.
func (s ReceiptUploads) Save(ctx context.Context, id uuid.UUID) error {
	budgetID := utils.MustBudgetID(ctx)
	u, err := s.Uploads.Get(ctx, budgetID, id)
	if errors.Is(err, repository.ErrNotFound) {
		return nil // discarded meanwhile
	}
	if err != nil {
		return err
	}
	if ctx, err = s.Access.As(utils.WithUserID(ctx, u.UploadedBy), u.UploadedBy); err != nil {
		return err
	}
	return s.settle(WithAuditSource(ctx, "RECEIPT"), id, func(ctx context.Context, u *model.ReceiptUpload) (*uuid.UUID, error) {
		if u.TransactionID != nil || u.Receipt == nil {
			return nil, nil
		}
		draft, missing := receiptDraft(*u)
		// A payment with the same number cannot validate a misread total.
		// The waiting view still offers candidate payments for manual linking.
		if missing != "" {
			u.Problem = missing
			return nil, nil
		}
		if err := s.TransactionRepo.LockForDedupe(ctx, budgetID, u.AccountID, -draft.Amount); err != nil {
			return nil, err
		}
		payments, err := s.payments(ctx, *u, draft)
		if err != nil {
			return nil, err
		}
		if len(payments) > 0 {
			only := len(payments) == 1 || !samePaise(payments[1].Amount, draft.Amount)
			if p := payments[0]; only && samePaise(p.Amount, draft.Amount) && !p.HasDocuments {
				u.Matched = true
				return &p.ID, nil
			}
			u.Problem = "This may be a payment you already have."
			return nil, nil
		}
		return s.create(ctx, *u, draft, model.TransactionStatusUnapproved)
	})
}

func samePaise(a, b float64) bool { return math.Abs(a-b) < 0.005 }

// settle runs decide on a locked bill, saves it, and attaches the bill to the
// transaction decide returns. Clients hear of the transaction afterwards.
func (s ReceiptUploads) settle(
	ctx context.Context, id uuid.UUID, decide func(context.Context, *model.ReceiptUpload) (*uuid.UUID, error),
) error {
	budgetID := utils.MustBudgetID(ctx)
	var settled *uuid.UUID
	err := s.DBTxn.Do(ctx, func(ctx context.Context) error {
		settled = nil // the transaction may run again
		u, err := s.Uploads.Lock(ctx, budgetID, id)
		if err != nil {
			return err
		}
		txn, err := decide(ctx, u)
		if err != nil {
			return err
		}
		if txn != nil {
			if err := s.attach(ctx, u, *txn); err != nil {
				return err
			}
			settled = txn
		}
		return s.Uploads.Save(ctx, *u)
	})
	if err != nil || settled == nil {
		return err
	}
	// Not the phone notification: it tags the transaction with where the phone
	// is now, which for a bill is seldom the shop.
	if txn, err := s.TransactionRepo.GetById(ctx, budgetID, *settled); err == nil && s.Websocket != nil {
		if err := s.Websocket.SendNotification(ctx, budgetID, model.EventTransactionCreated, []model.Transaction{*txn}); err != nil {
			logger.Logger(ctx).Warn("couldn't announce a bill's transaction", "transactionId", *settled, "error", err)
		}
	}
	return nil
}

// attach makes the bill's file a document of the transaction, along with what
// was read off it, so its split can be suggested without reading it again.
func (s ReceiptUploads) attach(ctx context.Context, u *model.ReceiptUpload, txn uuid.UUID) error {
	doc, err := s.Documents.Attach(ctx, txn, u.StoragePath, u.MimeType, u.SizeBytes)
	if err != nil {
		return err
	}
	u.TransactionID, u.DocumentID, u.Problem = &txn, &doc.ID, ""
	if u.Receipt == nil {
		return nil
	}
	reading := uuid.New()
	if err := s.Reads.Start(ctx, u.BudgetID, model.ReceiptRead{
		TransactionID: txn, DocumentIDs: []uuid.UUID{doc.ID}, RequestedBy: u.UploadedBy,
	}, reading); err != nil {
		return err
	}
	return s.Reads.Finish(ctx, u.BudgetID, txn, reading, u.Receipt, "")
}

func (s ReceiptUploads) create(ctx context.Context, u model.ReceiptUpload, d model.ReceiptDraft, status model.TransactionStatus) (*uuid.UUID, error) {
	payee, err := s.payee(ctx, d.Shop)
	if err != nil {
		return nil, err
	}
	txn := model.Transaction{
		AccountID: &u.AccountID, PayeeID: &payee, CategoryID: d.CategoryID,
		Amount: -d.Amount, Date: model.Date(d.Date), Status: status,
	}
	for _, p := range d.Parts {
		txn.CategoryParts = append(txn.CategoryParts, model.CategoryPart{CategoryID: p.CategoryID, Amount: -p.Amount})
	}
	created, err := s.Transactions.CreateInTx(ctx, txn)
	if err != nil {
		return nil, err
	}
	return &created[0].ID, nil
}

// createSeparate is for an explicit decision to add a new payment. Respect
// that choice for existing candidates, but ask again if a bank alert won the
// race while we waited. If we win, the alert will find the attached receipt.
func (s ReceiptUploads) createSeparate(ctx context.Context, u model.ReceiptUpload, d model.ReceiptDraft, status model.TransactionStatus) (*uuid.UUID, error) {
	before, err := s.payments(ctx, u, d)
	if err != nil {
		return nil, err
	}
	if err := s.TransactionRepo.LockForDedupe(ctx, u.BudgetID, u.AccountID, -d.Amount); err != nil {
		return nil, err
	}
	after, err := s.payments(ctx, u, d)
	if err != nil {
		return nil, err
	}
	for _, payment := range after {
		if !slices.ContainsFunc(before, func(p model.ReceiptPayment) bool { return p.ID == payment.ID }) {
			return nil, errs.New(errs.CodeJobInvalidState, "A matching payment just arrived. Reload the bill and check the payment before adding it.")
		}
	}
	return s.create(ctx, u, d, status)
}

// payee finds the shop by name, or adds it.
func (s ReceiptUploads) payee(ctx context.Context, name string) (uuid.UUID, error) {
	found, err := s.Payees.Search(ctx, name)
	if err != nil {
		return uuid.Nil, errs.Wrap(errs.CodePayeeLookupFailed, "search payees", err)
	}
	for _, p := range found {
		if strings.EqualFold(p.Name, name) && p.TransferAccountID == nil {
			return p.ID, nil
		}
	}
	created, err := s.Payees.Create(ctx, model.Payee{Name: name})
	if err != nil {
		return uuid.Nil, errs.Wrap(errs.CodePayeeCreateFailed, "create payee", err)
	}
	return created.ID, nil
}

// own is a bill of the caller's. Nobody else is told it exists.
func (s ReceiptUploads) own(ctx context.Context, id uuid.UUID) (*model.ReceiptUpload, error) {
	user, err := utils.UserIDFromContext(ctx)
	if err != nil {
		return nil, err
	}
	u, err := s.Uploads.Get(ctx, utils.MustBudgetID(ctx), id)
	if err != nil {
		return nil, err
	}
	if u.UploadedBy != user {
		return nil, repository.ErrNotFound
	}
	return u, nil
}

// Finish settles a waiting bill the way its owner says.
func (s ReceiptUploads) Finish(ctx context.Context, id uuid.UUID, in ReceiptFinish) (model.ReceiptUploadView, error) {
	var none model.ReceiptUploadView
	if _, err := s.own(ctx, id); err != nil {
		return none, err
	}
	budgetID := utils.MustBudgetID(ctx)
	if in.TransactionID == nil {
		in.PayeeName = strings.TrimSpace(in.PayeeName)
		in.Amount = math.Round(in.Amount*100) / 100
		day, err := time.Parse(time.DateOnly, in.Date)
		switch {
		case in.PayeeName == "":
			return none, errs.New(errs.CodeInvalidArgument, "Enter who you paid.")
		case !(in.Amount > 0) || math.IsInf(in.Amount, 0):
			return none, errs.New(errs.CodeInvalidArgument, "Enter an amount above zero.")
		case err != nil || day.After(time.Now().Add(24*time.Hour)):
			return none, errs.New(errs.CodeInvalidArgument, "Choose the date you paid.")
		}
		if err := s.checkAccount(ctx, budgetID, in.AccountID); err != nil {
			return none, err
		}
	}
	err := s.settle(ctx, id, func(ctx context.Context, u *model.ReceiptUpload) (*uuid.UUID, error) {
		if u.TransactionID != nil {
			return nil, errReceiptSettled
		}
		if in.TransactionID != nil {
			txn, err := s.TransactionRepo.GetById(ctx, budgetID, *in.TransactionID)
			if err != nil || txn.Deleted || txn.Amount >= 0 || txn.TransferAccountID != nil {
				return nil, errs.New(errs.CodeInvalidArgument, "That payment isn't there any more.")
			}
			u.Matched = true
			return in.TransactionID, nil
		}
		draft := model.ReceiptDraft{Shop: in.PayeeName, Date: in.Date, Amount: in.Amount, CategoryID: in.CategoryID}
		if draft.CategoryID == nil {
			if read, _ := receiptDraft(*u); samePaise(read.Amount, in.Amount) {
				draft.Parts = read.Parts
			}
			if draft.Parts == nil {
				return nil, errs.New(errs.CodeInvalidArgument, "Choose a category.")
			}
		}
		u.AccountID, u.Matched = in.AccountID, false
		return s.createSeparate(ctx, *u, draft, model.TransactionStatusManual)
	})
	if err != nil {
		return none, err
	}
	return s.viewOwn(ctx, id)
}

// Separate takes a bill off the payment it joined and adds it as its own
// transaction, or leaves it waiting when something is missing.
func (s ReceiptUploads) Separate(ctx context.Context, id uuid.UUID) (model.ReceiptUploadView, error) {
	if _, err := s.own(ctx, id); err != nil {
		return model.ReceiptUploadView{}, err
	}
	err := s.settle(ctx, id, func(ctx context.Context, u *model.ReceiptUpload) (*uuid.UUID, error) {
		if !u.Matched || u.DocumentID == nil {
			return nil, errs.New(errs.CodeJobInvalidState, "This bill isn't on a payment that was already there.")
		}
		document := *u.DocumentID
		u.TransactionID, u.DocumentID, u.Matched = nil, nil, false
		// First, so the bill isn't deleted along with the document.
		if err := s.Uploads.Save(ctx, *u); err != nil {
			return nil, err
		}
		if err := s.Documents.Detach(ctx, document); err != nil {
			return nil, err
		}
		draft, missing := receiptDraft(*u)
		if missing != "" {
			u.Problem = missing
			return nil, nil
		}
		return s.createSeparate(ctx, *u, draft, model.TransactionStatusUnapproved)
	})
	if err != nil {
		return model.ReceiptUploadView{}, err
	}
	return s.viewOwn(ctx, id)
}

// Again reads a waiting bill once more.
func (s ReceiptUploads) Again(ctx context.Context, id uuid.UUID) (model.ReceiptUploadView, error) {
	if _, err := s.own(ctx, id); err != nil {
		return model.ReceiptUploadView{}, err
	}
	if s.Broker == nil {
		return model.ReceiptUploadView{}, errs.New(errs.CodeJobEnqueueFailed, "reading bills needs the job queue (JOB_DRIVER)")
	}
	budgetID := utils.MustBudgetID(ctx)
	err := s.DBTxn.Do(ctx, func(ctx context.Context) error {
		u, err := s.Uploads.Lock(ctx, budgetID, id)
		if err != nil {
			return err
		}
		if u.TransactionID != nil {
			return errReceiptSettled
		}
		if u.Problem == "" && time.Since(u.RequestedAt) <= receiptWait {
			return nil // it is being read
		}
		jobID, err := s.enqueue(ctx, budgetID, id)
		if err != nil {
			return err
		}
		return s.Uploads.Start(ctx, budgetID, id, jobID)
	})
	if err != nil {
		return model.ReceiptUploadView{}, err
	}
	return s.viewOwn(ctx, id)
}

func (s ReceiptUploads) viewOwn(ctx context.Context, id uuid.UUID) (model.ReceiptUploadView, error) {
	u, err := s.own(ctx, id)
	if err != nil {
		return model.ReceiptUploadView{}, err
	}
	return s.view(ctx, *u)
}

// Clear takes a settled bill off the list and discards one that isn't, with
// its file.
func (s ReceiptUploads) Clear(ctx context.Context, id uuid.UUID) error {
	if _, err := s.own(ctx, id); err != nil {
		return err
	}
	budgetID, file := utils.MustBudgetID(ctx), ""
	err := s.DBTxn.Do(ctx, func(ctx context.Context) error {
		file = ""
		u, err := s.Uploads.Lock(ctx, budgetID, id)
		if err != nil {
			return err
		}
		if u.TransactionID != nil {
			u.Hidden = true
			return s.Uploads.Save(ctx, *u)
		}
		file = u.StoragePath
		return s.Uploads.Delete(ctx, budgetID, id)
	})
	if err == nil && file != "" {
		s.deleteFile(ctx, file)
	}
	return err
}

// File opens a bill: for its owner, or for cipher while it is being read.
func (s ReceiptUploads) File(ctx context.Context, id uuid.UUID) (*model.ReceiptUpload, io.ReadSeekCloser, error) {
	var u *model.ReceiptUpload
	var err error
	if utils.VerifiedInternalFromContext(ctx) {
		u, err = s.Uploads.Get(ctx, utils.MustBudgetID(ctx), id)
		if err == nil && (u.Receipt != nil || u.TransactionID != nil) {
			err = repository.ErrNotFound
		}
	} else {
		u, err = s.own(ctx, id)
	}
	if err != nil {
		return nil, nil, err
	}
	f, err := s.Store.Open(u.StoragePath)
	if err != nil {
		return nil, nil, fmt.Errorf("open bill: %w", err)
	}
	return u, f, nil
}

func (s ReceiptUploads) deleteFile(ctx context.Context, path string) {
	if err := s.Store.Delete(path); err != nil {
		logger.Logger(ctx).Warn("couldn't delete a bill's file", "path", path, "error", err)
	}
}
