package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"strings"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
)

type fakeReceipts struct {
	repository.CategoryRepository
	repository.ReceiptReadRepository
	category uuid.UUID
	noModel  error
	readErr  error
	saved    *model.Receipt
	problem  string
	job      uuid.UUID
}

func (f *fakeReceipts) Read(context.Context, uuid.UUID) (ports.ReceiptReader, error) {
	return f, f.noModel
}
func (f *fakeReceipts) Sort(context.Context, uuid.UUID) (ports.ReceiptSorter, error) { return f, nil }

func (f *fakeReceipts) ReadReceipt(context.Context, [][]byte) (model.Receipt, error) {
	return model.Receipt{Total: 50, Items: []model.ReceiptItem{{Name: "secret milk", Amount: 50}}}, f.readErr
}

func (f *fakeReceipts) SortReceipt(_ context.Context, r model.Receipt, c []model.CategorySimplified) (model.Receipt, error) {
	if len(c) != 1 || c[0].ID != f.category {
		return r, errors.New("Uncategorized was offered")
	}
	r.Items[0].CategoryID = &c[0].ID
	return r, nil
}

func (f *fakeReceipts) GetAllSimplified(context.Context, uuid.UUID) ([]model.CategorySimplified, error) {
	return []model.CategorySimplified{{ID: f.category, Name: "Food"}, {ID: uuid.New(), Name: "Uncategorized"}}, nil
}

func (f *fakeReceipts) Finish(_ context.Context, _, _, jobID uuid.UUID, r *model.Receipt, problem string) error {
	f.saved, f.problem, f.job = r, problem, jobID
	return nil
}

func TestReceiptRead(t *testing.T) {
	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	budget, txn := uuid.New(), uuid.New()
	payload, _ := json.Marshal(model.ReceiptReadPayload{TransactionID: txn, DocumentIDs: []uuid.UUID{uuid.New()}})
	run := func(f *fakeReceipts, file []byte) (json.RawMessage, error) {
		return receiptRead(ReceiptDeps{Pipeline: f, Categories: f, Reads: f, File: func(_ context.Context, id, _ uuid.UUID) ([]byte, error) {
			if id != txn {
				t.Errorf("fetched for %s, want %s", id, txn)
			}
			return file, nil
		}})(context.Background(), &job.Job{ID: uuid.New(), BudgetID: &budget, Payload: payload})
	}

	f := &fakeReceipts{category: uuid.New()}
	result, err := run(f, picture.Bytes())
	if err != nil || f.saved == nil || *f.saved.Items[0].CategoryID != f.category || f.problem != "" || f.job == uuid.Nil {
		t.Fatalf("saved %+v %q, %v", f.saved, f.problem, err)
	}
	if strings.Contains(string(result), "milk") {
		t.Errorf("the job keeps what was bought: %s", result)
	}

	for name, test := range map[string]struct {
		f    *fakeReceipts
		file []byte
		want string
	}{
		"no model":    {&fakeReceipts{noModel: errs.New(errs.CodeAIProviderNotConfigured, "x")}, picture.Bytes(), "No AI model is set up"},
		"not a photo": {&fakeReceipts{}, []byte("hello"), "This kind of photo"},
		"model fails": {&fakeReceipts{readErr: errors.New("dial tcp 10.0.0.1: refused")}, picture.Bytes(), "The receipt couldn't be read."},
	} {
		if _, err := run(test.f, test.file); err == nil || test.f.saved != nil || !strings.HasPrefix(test.f.problem, test.want) {
			t.Errorf("%s: saved %+v %q, %v", name, test.f.saved, test.f.problem, err)
		}
	}
}
