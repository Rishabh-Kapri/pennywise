package worker

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/factory"
	"strings"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/pipeline"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
)

type fakeReceipts struct {
	factory.ReceiptPipeline
	repository.CategoryRepository
	repository.ReceiptReadRepository
	category uuid.UUID
	noModel  error
	readErr  error
	saved    *model.Receipt
	problem  string
	job      uuid.UUID
	current  uuid.UUID // the job the reading waits for
	dropped  bool
	off      bool // receipts aren't read by themselves
	email    model.Receipt
	during   func() // runs while the model reads
}

func (f *fakeReceipts) Get(context.Context, uuid.UUID, uuid.UUID) (*model.ReceiptRead, error) {
	return &model.ReceiptRead{JobID: &f.current}, nil
}

func (f *fakeReceipts) Drop(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) error {
	f.dropped = true
	return nil
}

func (f *fakeReceipts) Read(context.Context, uuid.UUID) (ports.ReceiptReader, error) {
	return f, f.noModel
}
func (f *fakeReceipts) Sort(context.Context, uuid.UUID) (ports.ReceiptSorter, error) { return f, nil }

func (f *fakeReceipts) Email(context.Context, uuid.UUID) (ports.EmailedReceiptReader, error) {
	return emailReader{f}, f.noModel
}

func (f *fakeReceipts) Automatic(context.Context, uuid.UUID) (bool, bool, error) {
	return !f.off, true, nil
}

// emailReader reads a fixed receipt off an email, and another off its PDF.
type emailReader struct{ *fakeReceipts }

func (e emailReader) ReadReceiptText(context.Context, string) (model.Receipt, error) {
	return e.email, e.readErr
}

func (f *fakeReceipts) Bill(context.Context, uuid.UUID) (ports.BillReader, error) { return nil, nil }

func (f *fakeReceipts) ReadReceipt(context.Context, [][]byte) (model.Receipt, error) {
	if f.during != nil {
		f.during()
	}
	return model.Receipt{Total: 50, Items: []model.ReceiptItem{{Name: "secret milk", Amount: 50}}}, f.readErr
}

func (f *fakeReceipts) SortReceipt(_ context.Context, r model.Receipt, c []model.CategorySimplified, _ []string) (model.Receipt, error) {
	if len(c) != 1 || c[0].ID != f.category {
		return r, errors.New("Uncategorized was offered")
	}
	r.Items[0].CategoryID = &c[0].ID
	return r, nil
}

func (f *fakeReceipts) SortLikeBefore(_ context.Context, items []model.ReceiptItem, _ []model.CategorySimplified, past []ports.PastAnswer) ([]ports.ReceiptPick, error) {
	return []ports.ReceiptPick{{CategoryID: &past[0].To}}, nil
}

// fakeReceiptMemory has one past answer, for everything.
type fakeReceiptMemory struct {
	to         uuid.UUID
	err        error
	remembered []uuid.UUID
}

func (m *fakeReceiptMemory) File(ctx context.Context, _ uuid.UUID, r model.Receipt, _ []model.CategorySimplified,
	again func(context.Context, []model.ReceiptItem, []ports.PastAnswer) ([]ports.ReceiptPick, error),
) (model.Receipt, error) {
	if m.err != nil || m.to == uuid.Nil {
		return r, m.err
	}
	picks, err := again(ctx, r.Items, []ports.PastAnswer{{To: m.to}})
	r.Items[0].CategoryID = picks[0].CategoryID
	return r, err
}

func (m *fakeReceiptMemory) Known(context.Context, uuid.UUID) ([]string, error) { return nil, nil }

func (m *fakeReceiptMemory) Remember(_ context.Context, _, id uuid.UUID) error {
	m.remembered = append(m.remembered, id)
	return m.err
}

func (f *fakeReceipts) GetAllSimplified(context.Context, uuid.UUID) ([]model.CategorySimplified, error) {
	return []model.CategorySimplified{{ID: f.category, Name: "Food"}, {ID: uuid.New(), Name: "Uncategorized"}}, nil
}

func (f *fakeReceipts) Finish(_ context.Context, _, _, jobID uuid.UUID, r *model.Receipt, problem string) error {
	f.saved, f.problem, f.job = r, problem, jobID
	return nil
}

// fakePages takes only "photo" for a picture.
type fakePages struct{}

func (fakePages) Pages(_ context.Context, files [][]byte) ([][]byte, error) {
	for _, file := range files {
		if string(file) != "photo" {
			return nil, errs.New(errs.CodeInvalidArgument, "Not a photo.")
		}
	}
	return files, nil
}

func TestReceiptRead(t *testing.T) {
	budget, txn := uuid.New(), uuid.New()
	payload, _ := json.Marshal(model.ReceiptReadPayload{TransactionID: txn, DocumentIDs: []uuid.UUID{uuid.New()}})
	memory := &fakeReceiptMemory{}
	run := func(f *fakeReceipts, file []byte) (json.RawMessage, error) {
		f.current = uuid.New()
		return receiptRead(ReceiptDeps{Memory: memory, Pipeline: f, Pages: fakePages{}, Categories: f, Reads: f, File: func(_ context.Context, id, _ uuid.UUID) ([]byte, error) {
			if id != txn {
				t.Errorf("fetched for %s, want %s", id, txn)
			}
			return file, nil
		}})(context.Background(), &job.Job{ID: f.current, BudgetID: &budget, Payload: payload})
	}

	f := &fakeReceipts{category: uuid.New()}
	result, err := run(f, []byte("photo"))
	if err != nil || f.saved == nil || *f.saved.Items[0].CategoryID != f.category || f.problem != "" || f.job == uuid.Nil {
		t.Fatalf("saved %+v %q, %v", f.saved, f.problem, err)
	}
	if strings.Contains(string(result), "milk") {
		t.Errorf("the job keeps what was bought: %s", result)
	}
	if len(memory.remembered) != 1 || memory.remembered[0] != txn || *f.saved.Items[0].SuggestedID != f.category {
		t.Errorf("remembered %v, suggested %v", memory.remembered, f.saved.Items[0].SuggestedID)
	}

	// What people did before changes the suggestion. Without memory it still works.
	memory.to = uuid.New()
	if _, err := run(f, []byte("photo")); err != nil || *f.saved.Items[0].CategoryID != memory.to || *f.saved.Items[0].SuggestedID != memory.to {
		t.Errorf("saved %+v, %v", f.saved, err)
	}
	memory.err = errors.New("down")
	if _, err := run(f, []byte("photo")); err != nil || *f.saved.Items[0].CategoryID != f.category {
		t.Errorf("saved %+v, %v", f.saved, err)
	}
	memory.err = nil

	for name, test := range map[string]struct {
		f    *fakeReceipts
		file []byte
		want string
	}{
		"no model":    {&fakeReceipts{noModel: errs.New(errs.CodeAIProviderNotConfigured, "x")}, []byte("photo"), "No AI model is set up"},
		"not a photo": {&fakeReceipts{}, []byte("hello"), "Not a photo."},
		"model fails": {&fakeReceipts{readErr: errors.New("dial tcp 10.0.0.1: refused")}, []byte("photo"), "The receipt couldn't be read."},
	} {
		if _, err := run(test.f, test.file); err == nil || test.f.saved != nil || !strings.HasPrefix(test.f.problem, test.want) {
			t.Errorf("%s: saved %+v %q, %v", name, test.f.saved, test.f.problem, err)
		}
	}
}

// Readings nobody waits for go one at a time, and give way to a newer one.
func TestReceiptReadInTurn(t *testing.T) {
	budget := uuid.New()
	jobFor := func(f *fakeReceipts, trigger model.ReceiptTrigger) *job.Job {
		payload, _ := json.Marshal(model.ReceiptReadPayload{TransactionID: uuid.New(), Trigger: trigger})
		return &job.Job{ID: f.current, BudgetID: &budget, Payload: payload}
	}
	f := &fakeReceipts{category: uuid.New(), current: uuid.New()}
	read := receiptRead(ReceiptDeps{Memory: &fakeReceiptMemory{}, Pipeline: f, Pages: fakePages{}, Categories: f, Reads: f})

	during := 0
	f.during = func() {
		during++
		f.during = nil
		if _, err := read(context.Background(), jobFor(f, model.ReceiptCatchUp)); err == nil || !strings.Contains(err.Error(), "another receipt") {
			t.Errorf("a second one ran beside it: %v", err)
		}
		if _, err := read(context.Background(), jobFor(f, "")); err != nil {
			t.Errorf("one a person waits for was held up: %v", err)
		}
	}
	if _, err := read(context.Background(), jobFor(f, model.ReceiptAttached)); err != nil || during != 1 {
		t.Fatalf("ran %d, %v", during, err)
	}
	f.saved = nil
	if _, err := read(context.Background(), jobFor(f, model.ReceiptAttached)); err != nil || f.saved == nil {
		t.Errorf("the next one didn't get its turn: %v", err)
	}

	f.saved = nil
	old := jobFor(f, model.ReceiptAttached)
	f.current = uuid.New()
	if _, err := read(context.Background(), old); err != nil || f.saved != nil {
		t.Errorf("a replaced reading ran: %+v, %v", f.saved, err)
	}

	// Without a model, one nobody asked for is left unread. Others say why.
	f.noModel = errs.New(errs.CodeAIProviderNotConfigured, "x")
	if _, err := read(context.Background(), jobFor(f, model.ReceiptAttached)); err != nil || !f.dropped || f.problem != "" {
		t.Errorf("dropped %v, problem %q, %v", f.dropped, f.problem, err)
	}
	if _, err := read(context.Background(), jobFor(f, model.ReceiptCatchUp)); err == nil || f.problem == "" {
		t.Errorf("problem %q, %v", f.problem, err)
	}
}

type fakeUploads struct {
	repository.ReceiptUploadRepository
	upload  model.ReceiptUpload
	settled bool
}

func (f *fakeUploads) Get(context.Context, uuid.UUID, uuid.UUID) (*model.ReceiptUpload, error) {
	return &f.upload, nil
}
func (f *fakeUploads) Finish(_ context.Context, _, _, jobID uuid.UUID, r *model.Receipt, problem string) (bool, error) {
	if f.settled {
		return false, nil
	}
	f.upload.JobID, f.upload.Receipt, f.upload.Problem = &jobID, r, problem
	return true, nil
}

// A bill added on its own is read the same way, then handed to the API to settle.
func TestReceiptReadUpload(t *testing.T) {
	budget, id := uuid.New(), uuid.New()
	payload, _ := json.Marshal(model.ReceiptReadPayload{UploadID: &id})
	j := &job.Job{ID: uuid.New(), BudgetID: &budget, Payload: payload}
	fetched := 0
	run := func(f *fakeReceipts, uploads *fakeUploads) (*fakeBroker, error) {
		broker := &fakeBroker{}
		_, err := receiptRead(ReceiptDeps{Memory: &fakeReceiptMemory{}, Pipeline: f, Pages: fakePages{}, Categories: f, Uploads: uploads, Broker: broker,
			UploadFile: func(context.Context, uuid.UUID) ([]byte, error) { fetched++; return []byte("photo"), nil },
		})(context.Background(), j)
		return broker, err
	}

	uploads, f := &fakeUploads{}, &fakeReceipts{category: uuid.New()}
	for attempt := range 2 { // the second finds it read, and only hands it over
		broker, err := run(f, uploads)
		if err != nil || uploads.upload.Receipt == nil || fetched != 1 || len(broker.got) != 1 || broker.got[0].jobType != model.JobTypeReceiptSave {
			t.Fatalf("attempt %d: %+v, fetched %d, queued %+v, %v", attempt, uploads.upload, fetched, broker.got, err)
		}
	}
	if broker, err := run(f, &fakeUploads{settled: true}); err != nil || len(broker.got) != 0 {
		t.Errorf("one a person settled was handed over: %+v, %v", broker.got, err)
	}
	failed := &fakeUploads{}
	if broker, err := run(&fakeReceipts{readErr: errors.New("x")}, failed); err == nil || failed.upload.Problem == "" || len(broker.got) != 0 {
		t.Errorf("a failure: %+v, queued %+v, %v", failed.upload, broker.got, err)
	}
}

// What a picked model read is kept even when the usual one can't sort it.
func TestPickedModelReadingSurvivesASortFailure(t *testing.T) {
	budget, picked := uuid.New(), uuid.New()
	for name, tt := range map[string]struct {
		model *model.ReceiptModel
		kept  bool
	}{
		"picked": {&model.ReceiptModel{ID: picked, IgnorePrivacy: true}, true},
		"usual":  {nil, false},
	} {
		f := &unsortable{fakeReceipts: fakeReceipts{category: uuid.New(), current: uuid.New()}}
		payload, _ := json.Marshal(model.ReceiptReadPayload{TransactionID: uuid.New(), DocumentIDs: []uuid.UUID{uuid.New()}, Model: tt.model})
		_, err := receiptRead(ReceiptDeps{
			Memory: &fakeReceiptMemory{}, Pipeline: f, Pages: fakePages{}, Categories: f, Reads: f,
			File: func(context.Context, uuid.UUID, uuid.UUID) ([]byte, error) { return []byte("photo"), nil },
		})(context.Background(), &job.Job{ID: f.current, BudgetID: &budget, Payload: payload})
		if (err == nil) != tt.kept || (f.saved != nil) != tt.kept {
			t.Errorf("%s: saved %+v, %v", name, f.saved, err)
		}
		if tt.kept && (len(f.saved.Items) != 1 || f.saved.Items[0].CategoryID != nil) {
			t.Errorf("%s: %+v", name, f.saved.Items)
		}
		if got := f.asked; tt.model != nil && (got == nil || *got != *tt.model) {
			t.Errorf("%s: the reader was built for %+v", name, got)
		}
	}
}

type unsortable struct {
	fakeReceipts
	asked *model.ReceiptModel
}

func (f *unsortable) Read(ctx context.Context, _ uuid.UUID) (ports.ReceiptReader, error) {
	if pick, ok := pipeline.ReceiptModelFrom(ctx); ok {
		f.asked = &pick
	}
	return f, nil
}

func (f *unsortable) Sort(context.Context, uuid.UUID) (ports.ReceiptSorter, error) {
	return nil, errs.New(errs.CodeAIProviderNotConfigured, "no model")
}
