package service

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// billWorld is everything a bill touches, in memory.
type billWorld struct {
	bill     *model.ReceiptUpload
	payments []model.ReceiptPayment
	created  []model.Transaction
	attached []uuid.UUID
	detached int
	read     *model.Receipt
	queued   []string
	files    map[string][]byte

	createErr error // what adding its transaction fails with
}

type billUploads struct {
	repository.ReceiptUploadRepository
	*billWorld
}

func (w billUploads) Get(ctx context.Context, b, id uuid.UUID) (*model.ReceiptUpload, error) {
	return w.Lock(ctx, b, id)
}
func (w billUploads) Create(_ context.Context, u model.ReceiptUpload) (*model.ReceiptUpload, error) {
	u.CreatedAt, u.RequestedAt = time.Now(), time.Now()
	w.bill = &u
	return &u, nil
}
func (w billUploads) Lock(_ context.Context, _, id uuid.UUID) (*model.ReceiptUpload, error) {
	if w.bill == nil || w.bill.ID != id {
		return nil, repository.ErrNotFound
	}
	u := *w.bill
	return &u, nil
}
func (w billUploads) SameFile(_ context.Context, _ uuid.UUID, hash string) (*model.ReceiptUpload, error) {
	if w.bill != nil && w.bill.ContentHash == hash {
		return w.bill, nil
	}
	return nil, nil
}
func (w billUploads) Save(_ context.Context, u model.ReceiptUpload) error { w.bill = &u; return nil }
func (w billUploads) Delete(context.Context, uuid.UUID, uuid.UUID) error  { w.bill = nil; return nil }
func (w billUploads) Payments(context.Context, uuid.UUID, uuid.UUID, float64, string, int) ([]model.ReceiptPayment, error) {
	return w.payments, nil
}
func (w billUploads) Payment(_ context.Context, _, id uuid.UUID) (*model.ReceiptPayment, error) {
	return &model.ReceiptPayment{ID: id}, nil
}

type billReads struct {
	repository.ReceiptReadRepository
	w *billWorld
}

func (r billReads) Start(context.Context, uuid.UUID, model.ReceiptRead, uuid.UUID) error { return nil }
func (r billReads) Finish(_ context.Context, _, _, _ uuid.UUID, read *model.Receipt, _ string) error {
	r.w.read = read
	return nil
}

type billBroker struct {
	job.Broker
	w *billWorld
}

func (b billBroker) Enqueue(_ context.Context, _ string, payload []byte, _ ...job.EnqueueOption) (job.EnqueueResult, error) {
	b.w.queued = append(b.w.queued, string(payload))
	return job.EnqueueResult{JobID: uuid.New()}, nil
}

type billTxns struct{ w *billWorld }

func (s billTxns) CreateInTx(_ context.Context, txn model.Transaction) ([]model.Transaction, error) {
	if s.w.createErr != nil {
		return nil, s.w.createErr
	}
	txn.ID = uuid.New()
	s.w.created = append(s.w.created, txn)
	return []model.Transaction{txn}, nil
}

type billTxnRepo struct {
	repository.TransactionRepository
	onLock func(uuid.UUID, float64)
}

func (r billTxnRepo) LockForDedupe(_ context.Context, _, accountID uuid.UUID, amount float64) error {
	if r.onLock != nil {
		r.onLock(accountID, amount)
	}
	return nil
}
func (billTxnRepo) GetById(_ context.Context, _, id uuid.UUID) (*model.Transaction, error) {
	return &model.Transaction{ID: id, Amount: -100}, nil
}

type billDocs struct{ w *billWorld }

func (d billDocs) Attach(_ context.Context, txn uuid.UUID, _, _ string, _ int64) (*model.TransactionDocument, error) {
	d.w.attached = append(d.w.attached, txn)
	return &model.TransactionDocument{ID: uuid.New()}, nil
}
func (d billDocs) Detach(context.Context, uuid.UUID) error { d.w.detached++; return nil }

type billAccounts struct{ repository.AccountRepository }

func (billAccounts) GetById(_ context.Context, _, id uuid.UUID) (*model.Account, error) {
	return &model.Account{ID: id, Type: "savings"}, nil
}

type billPayees struct{ PayeeService }

func (billPayees) Search(context.Context, string) ([]model.Payee, error) { return nil, nil }
func (billPayees) Create(_ context.Context, p model.Payee) (*model.Payee, error) {
	p.ID = uuid.New()
	return &p, nil
}

type billStore struct{ w *billWorld }

func (s billStore) Save(dir, name string, r io.Reader) (string, error) {
	data, err := io.ReadAll(r)
	s.w.files[dir+"/"+name] = data
	return dir + "/" + name, err
}
func (s billStore) Open(string) (io.ReadSeekCloser, error) { return nil, nil }
func (s billStore) Delete(path string) error               { delete(s.w.files, path); return nil }

type billSharing struct{ repository.DocumentSharing }

func (billSharing) Shared(context.Context, uuid.UUID) (uuid.UUID, map[uuid.UUID]map[string]bool, error) {
	return uuid.Nil, nil, nil
}
func (billSharing) MailOwners(context.Context, uuid.UUID) (map[string]uuid.UUID, error) {
	return nil, nil
}

// testBills are the services wired together, with every method at hand.
type testBills struct {
	ReceiptIntake
	ReceiptMatching
	ReceiptAnswers
	ReceiptInbox
	receiptShelf
}

func newBills() (testBills, *billWorld, context.Context) {
	w := &billWorld{files: map[string][]byte{}}
	s := NewReceiptUploads(ReceiptUploadDeps{
		Uploads: billUploads{billWorld: w}, Reads: billReads{w: w}, Accounts: billAccounts{}, TransactionRepo: billTxnRepo{},
		Transactions: billTxns{w: w}, Payees: billPayees{}, Documents: billDocs{w: w}, Store: billStore{w},
		Access: NewDocumentAccessPolicy(billSharing{}, nil, nil), Broker: billBroker{w: w}, DBTxn: fakeDBTxn{},
	})
	return testBills{s.Intake, s.Matching, s.Answers, s.Inbox, s.Intake.shelf}, w, utils.WithUserID(utils.WithBudgetID(context.Background(), uuid.New()), uuid.New())
}

func pngFile(t *testing.T, w, h int) []byte {
	t.Helper()
	var out bytes.Buffer
	require.NoError(t, png.Encode(&out, image.NewRGBA(image.Rect(0, 0, w, h))))
	return out.Bytes()
}

func TestReceiptUploads(t *testing.T) {
	food, home := uuid.New(), uuid.New()
	today := time.Now().Format(time.DateOnly)
	bill := func(change func(*model.Receipt)) *model.Receipt {
		r := &model.Receipt{Currency: "INR", Shop: "Corner Shop", Date: today, Total: 100, Items: []model.ReceiptItem{
			{Name: "rice", Amount: 60, CategoryID: &food}, {Name: "soap", Amount: 40, CategoryID: &home}}}
		if change != nil {
			change(r)
		}
		return r
	}
	// read adds a bill and settles it as if cipher had read r.
	read := func(t *testing.T, r *model.Receipt, payments ...model.ReceiptPayment) (testBills, *billWorld, context.Context, model.ReceiptUploadView) {
		t.Helper()
		s, w, ctx := newBills()
		added, err := s.Add(ctx, uuid.New(), []ScanPage{{Name: "a.png", Data: pngFile(t, 4, 4)}})
		require.NoError(t, err)
		require.Equal(t, model.ReceiptUploadReading, added.Status)
		require.Len(t, w.queued, 1)
		w.bill.Receipt, w.payments = r, payments
		require.NoError(t, s.Save(ctx, added.ID))
		view, err := s.viewOwn(ctx, added.ID)
		require.NoError(t, err)
		return s, w, ctx, view
	}
	exact := model.ReceiptPayment{ID: uuid.New(), Amount: 100}

	t.Run("becomes a split transaction waiting for approval", func(t *testing.T) {
		s, w, ctx, view := read(t, bill(nil))
		require.Equal(t, model.ReceiptUploadAdded, view.Status)
		txn := w.created[0]
		require.Equal(t, model.TransactionStatusUnapproved, txn.Status)
		require.Equal(t, -100.0, txn.Amount)
		require.Equal(t, model.CategoryParts{{CategoryID: food, Amount: -60}, {CategoryID: home, Amount: -40}}, txn.CategoryParts)
		require.Equal(t, []uuid.UUID{txn.ID}, w.attached)
		require.NotNil(t, w.read)
		require.NoError(t, s.Save(ctx, view.ID)) // a repeated job
		require.Len(t, w.created, 1)
		_, err := s.Finish(ctx, view.ID, ReceiptFinish{TransactionID: &exact.ID})
		require.ErrorContains(t, err, "already been added")
	})
	t.Run("a bill without a printed currency is in rupees, a foreign one waits", func(t *testing.T) {
		_, w, _, view := read(t, bill(func(r *model.Receipt) { r.Currency = "" }))
		require.Equal(t, model.ReceiptUploadAdded, view.Status)
		require.Len(t, w.created[0].CategoryParts, 2)

		_, w, _, view = read(t, bill(func(r *model.Receipt) { r.Currency = "USD" }), exact)
		require.Equal(t, model.ReceiptUploadWaiting, view.Status)
		require.Zero(t, view.Draft.Amount)
		require.Empty(t, view.Payments)
		require.Empty(t, w.created)
	})
	t.Run("items that don't add up wait, even if a payment has that total", func(t *testing.T) {
		off := bill(func(r *model.Receipt) { r.Total = 150 })
		s, w, ctx, view := read(t, off)
		require.Empty(t, w.created)
		require.Equal(t, model.ReceiptUploadWaiting, view.Status)
		require.Contains(t, view.Problem, "₹50 less than the receipt's total of ₹150")
		require.Equal(t, 150.0, view.Draft.Amount)
		require.Equal(t, food, *view.Draft.CategoryID, "where most was spent")
		require.Empty(t, view.Draft.Parts)
		_, err := s.Finish(ctx, view.ID, ReceiptFinish{
			AccountID: view.AccountID, PayeeName: "Corner Shop", Date: today, Amount: 100, CategoryID: &food})
		require.NoError(t, err)
		require.Equal(t, -100.0, w.created[0].Amount)

		_, w, _, view = read(t, off, model.ReceiptPayment{ID: exact.ID, Amount: 150})
		require.Equal(t, model.ReceiptUploadWaiting, view.Status)
		require.Len(t, view.Payments, 1)
		require.Empty(t, w.attached)
		require.Empty(t, w.created)
	})
	t.Run("joins the one payment it matches, and can leave it", func(t *testing.T) {
		near := model.ReceiptPayment{ID: uuid.New(), Amount: 99.5}
		s, w, ctx, view := read(t, bill(nil), exact, near)
		require.Equal(t, model.ReceiptUploadMatched, view.Status)
		require.Empty(t, w.created)
		require.Equal(t, []uuid.UUID{exact.ID}, w.attached)

		view, err := s.Separate(ctx, view.ID)
		require.NoError(t, err)
		require.Equal(t, model.ReceiptUploadAdded, view.Status)
		require.Equal(t, 1, w.detached)
		require.Len(t, w.created, 1)
		_, err = s.Separate(ctx, view.ID)
		require.ErrorContains(t, err, "isn't on a payment")
	})
	t.Run("asks when it can't be sure", func(t *testing.T) {
		for name, payments := range map[string][]model.ReceiptPayment{
			"two match":            {exact, {ID: uuid.New(), Amount: 100}},
			"only a near one":      {{ID: uuid.New(), Amount: 99.5}},
			"it has a receipt too": {{ID: uuid.New(), Amount: 100, HasDocuments: true}},
		} {
			_, w, _, view := read(t, bill(nil), payments...)
			require.Equal(t, model.ReceiptUploadWaiting, view.Status, name)
			require.Equal(t, payments, view.Payments, name)
			require.Empty(t, w.created, name)
		}
		for want, change := range map[string]func(*model.Receipt){
			"The date couldn't be read.":                    func(r *model.Receipt) { r.Date = "" },
			"The shop and total couldn't be read.":          func(r *model.Receipt) { r.Shop, r.Total = "", 0 },
			"This doesn't look like a bill.":                func(r *model.Receipt) { *r = model.Receipt{} },
			"None of your categories fits what was bought.": func(r *model.Receipt) { r.Items[0].CategoryID, r.Items[1].CategoryID = nil, nil },
		} {
			_, w, _, view := read(t, bill(change))
			require.Equal(t, want, view.Problem)
			require.Empty(t, w.created)
		}
		for _, date := range []string{"2019-01-05", time.Now().AddDate(0, 0, 9).Format(time.DateOnly)} {
			_, _, _, view := read(t, bill(func(r *model.Receipt) { r.Date = date }))
			require.Equal(t, "The date couldn't be read.", view.Problem)
		}
	})
	t.Run("a person finishes one that waits", func(t *testing.T) {
		s, w, ctx, view := read(t, bill(func(r *model.Receipt) { r.Date = "" }))
		in := ReceiptFinish{AccountID: uuid.New(), PayeeName: " Shop ", Date: today, Amount: 90}
		_, err := s.Finish(ctx, view.ID, in)
		require.ErrorContains(t, err, "Choose a category") // the split was for 100
		in.Amount = 100
		view, err = s.Finish(ctx, view.ID, in)
		require.NoError(t, err)
		require.Equal(t, model.ReceiptUploadAdded, view.Status)
		require.Equal(t, model.TransactionStatusManual, w.created[0].Status)
		require.Len(t, w.created[0].CategoryParts, 2)
		require.Equal(t, in.AccountID, *w.created[0].AccountID)
	})
	t.Run("bank alert while a person finishes a bill", func(t *testing.T) {
		s, w, ctx, view := read(t, bill(func(r *model.Receipt) { r.Date = "" }))
		in := ReceiptFinish{AccountID: uuid.New(), PayeeName: "Shop", Date: today, Amount: 499.6, CategoryID: &food}
		bank := model.ReceiptPayment{ID: uuid.New(), Amount: 500}
		s.ReceiptAnswers.payments = billTxnRepo{onLock: func(id uuid.UUID, amount float64) {
			require.Equal(t, in.AccountID, id)
			require.Equal(t, -499.6, amount)
			w.payments = []model.ReceiptPayment{bank}
		}}
		_, err := s.Finish(ctx, view.ID, in)
		require.ErrorContains(t, err, "matching payment")
		require.Empty(t, w.created)
		require.Empty(t, w.attached)
		// The user may still deliberately add a separate transaction.
		_, err = s.Finish(ctx, view.ID, in)
		require.NoError(t, err)
		require.Len(t, w.created, 1)
		require.Equal(t, -499.6, w.created[0].Amount)
	})
	t.Run("only its owner can touch it, and discarding deletes the file", func(t *testing.T) {
		s, w, ctx, view := read(t, bill(func(r *model.Receipt) { r.Date = "" }))
		other := utils.WithUserID(ctx, uuid.New())
		require.ErrorIs(t, s.Clear(other, view.ID), repository.ErrNotFound)
		_, _, err := s.File(other, view.ID)
		require.ErrorIs(t, err, repository.ErrNotFound)
		require.Len(t, w.files, 1)
		require.NoError(t, s.Clear(ctx, view.ID))
		require.Empty(t, w.files)
		require.Nil(t, w.bill)
	})
	t.Run("clearing one that is settled keeps its file", func(t *testing.T) {
		s, w, ctx, view := read(t, bill(nil))
		require.NoError(t, s.Clear(ctx, view.ID))
		require.True(t, w.bill.Hidden)
		require.Len(t, w.files, 1)
	})
	t.Run("the same file isn't added twice", func(t *testing.T) {
		s, _, ctx, _ := read(t, bill(nil))
		_, err := s.Add(ctx, uuid.New(), []ScanPage{{Name: "b.png", Data: pngFile(t, 4, 4)}})
		require.ErrorContains(t, err, "already added")
	})
}

func TestReceiptFile(t *testing.T) {
	page := ScanPage{Name: "a.png", Data: pngFile(t, 20, 10)}
	pdf := ScanPage{Name: "a.pdf", Data: []byte("%PDF-1.4 x")}
	_, mime, _, err := receiptFile([]ScanPage{pdf})
	require.NoError(t, err)
	require.Equal(t, "application/pdf", mime)
	data, mime, ext, err := receiptFile([]ScanPage{page, page})
	require.NoError(t, err)
	require.Equal(t, "application/pdf", mime)
	require.Equal(t, ".pdf", ext)
	require.True(t, bytes.HasPrefix(data, []byte("%PDF-")))

	var jpg bytes.Buffer
	require.NoError(t, jpeg.Encode(&jpg, image.NewGray(image.Rect(0, 0, 9, 9)), nil))
	// Few bytes, but 100 million pixels: refused from its header alone.
	huge := bytes.Clone(jpg.Bytes())
	copy(huge[bytes.Index(huge, []byte{0xFF, 0xC0})+5:], []byte{0x27, 0x10, 0x27, 0x10}) // 10000 by 10000
	for want, files := range map[string][]ScanPage{
		"This photo is too large": {{Name: "big.jpg", Data: huge}},
		"Can't assemble":          {page, {Name: "big.jpg", Data: huge}},
		"Choose a photo":          nil,
		"on its own":              {page, pdf},
		"HEIC":                    {{Name: "a.heic", Data: []byte("\x00\x00\x00\x18ftypheic")}},
		"JPEG, PNG":               {{Name: "a.txt", Data: []byte("hello")}},
		"damaged":                 {page, {Name: "b.jpg", Data: jpg.Bytes()[:20]}},
	} {
		_, _, _, err := receiptFile(files)
		require.ErrorContains(t, err, want)
	}
}
