package service

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/storage"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type billFileRepo struct {
	repository.BillRepository
	files []model.BillFile
}

func (r *billFileRepo) KeepBillFiles(context.Context, uuid.UUID, uuid.UUID, string) (kept []int, _ error) {
	for _, f := range r.files {
		kept = append(kept, f.Position)
	}
	return kept, nil
}

func (r *billFileRepo) AddBillFile(_ context.Context, _, _ uuid.UUID, f model.BillFile) (bool, error) {
	r.files = append(r.files, f)
	return true, nil
}

func (r *billFileRepo) BillFiles(context.Context, uuid.UUID, uuid.UUID) ([]model.BillFile, error) {
	return append([]model.BillFile{}, r.files...), nil
}

func TestBillFilesAreKept(t *testing.T) {
	store, err := storage.NewLocalStore(t.TempDir())
	require.NoError(t, err)
	repo, budget, bill, owner := &billFileRepo{}, uuid.New(), uuid.New(), uuid.New()
	var asked []string
	down := true
	s := Bills{Repo: repo, Files: store, EmailFile: func(_ context.Context, in model.MailFileRequest) ([]byte, error) {
		asked = append(asked, in.FileName)
		switch {
		case in.FileName == "b.pdf" && down:
			return nil, errors.New("mailbox is down")
		case in.FileName == "c.pdf":
			return []byte("<html>"), nil
		}
		return []byte("%PDF " + in.FileName), nil
	}}
	msg := model.ReceivedMessage{Source: "email", MailAccount: "me@example.com", Attachments: []model.MessageAttachment{
		{FileName: "logo.png"}, {FileName: "a.pdf"}, {FileName: "b.pdf"}, {FileName: "c.pdf"}, {FileName: "d.pdf"},
	}}
	require.Error(t, s.SaveFiles(t.Context(), budget, bill, "k", msg))
	down = false
	require.NoError(t, s.SaveFiles(t.Context(), budget, bill, "k", msg))
	require.Equal(t, []string{"a.pdf", "b.pdf", "b.pdf", "c.pdf"}, asked, "saved ones aren't downloaded again, and a fourth isn't at all")
	require.Len(t, repo.files, 2, "what isn't a PDF isn't kept")

	as := func(user uuid.UUID) context.Context {
		return context.WithValue(utils.WithBudgetID(t.Context(), budget), accessKey{}, documentAccess{user: user, mailOwners: map[string]uuid.UUID{"me@example.com": owner}})
	}
	second := func(f model.BillFile) bool { return f.Position == 1 }
	body, size, err := s.OpenFile(as(owner), bill, second)
	require.NoError(t, err)
	defer body.Close()
	got, err := io.ReadAll(body)
	require.NoError(t, err)
	require.Equal(t, "%PDF b.pdf", string(got))
	require.EqualValues(t, len(got), size)
	_, _, err = s.OpenFile(as(uuid.New()), bill, second)
	require.ErrorIs(t, err, repository.ErrNotFound, "another member's mailbox")

	// A bill that was dropped, or one with no email, has nothing to keep.
	require.NoError(t, s.SaveFiles(t.Context(), budget, uuid.Nil, "k", msg))
	require.NoError(t, s.SaveFiles(t.Context(), budget, bill, "k", model.ReceivedMessage{Source: "sms"}))
	require.Len(t, asked, 4)
}
