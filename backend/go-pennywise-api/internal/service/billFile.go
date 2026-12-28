package service

import (
	"bytes"
	"context"
	"io"
	"path"
	"slices"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/google/uuid"
)

// SaveFiles keeps the PDFs of the message a bill came in, so the bill can be
// opened after the email is gone. Repeating it saves only what is missing.
func (s Bills) SaveFiles(ctx context.Context, budget, bill uuid.UUID, sourceKey string, m model.ReceivedMessage) error {
	pdfs := m.PDFs()
	if s.Files == nil || s.EmailFile == nil || bill == uuid.Nil || sourceKey == "" || len(pdfs) == 0 {
		return nil
	}
	saved, err := s.Repo.KeepBillFiles(ctx, budget, bill, sourceKey)
	if err != nil {
		return err
	}
	for i, pdf := range pdfs[:min(len(pdfs), model.MaxBillPDFs)] {
		if slices.Contains(saved, i) {
			continue
		}
		body, err := s.EmailFile(ctx, pdf)
		if err != nil {
			return err
		}
		if int64(len(body)) > MaxDocumentSizeBytes || !bytes.HasPrefix(body, []byte("%PDF")) {
			logger.Logger(ctx).Warn("bill file not kept: too large or not a PDF", "size", len(body))
			continue
		}
		f := model.BillFile{ID: uuid.New(), FileName: pdf.FileName, Size: int64(len(body)), Mailbox: pdf.Account, SourceKey: sourceKey, Position: i}
		if f.StoragePath, err = s.Files.Save(path.Join(budget.String(), "bills"), f.ID.String()+".pdf", bytes.NewReader(body)); err != nil {
			return err
		}
		added, err := s.Repo.AddBillFile(ctx, budget, bill, f)
		if err != nil || !added {
			if gone := s.Files.Delete(f.StoragePath); gone != nil {
				logger.Logger(ctx).Warn("error cleaning up a bill file", "error", gone)
			}
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// openFiles leaves the files whose mailbox the caller may read.
func openFiles(ctx context.Context, files []model.BillFile) []model.BillFile {
	return slices.DeleteFunc(files, func(f model.BillFile) bool { return !access(ctx).email(f.Mailbox) })
}

// OpenFile opens the saved PDF of a bill that pick chooses. ErrNotFound when
// there is none the caller may open.
func (s Bills) OpenFile(ctx context.Context, bill uuid.UUID, pick func(model.BillFile) bool) (io.ReadCloser, int64, error) {
	files, err := s.Repo.BillFiles(ctx, utils.MustBudgetID(ctx), bill)
	if err != nil {
		return nil, 0, err
	}
	files = openFiles(ctx, files)
	i := slices.IndexFunc(files, pick)
	if i < 0 || s.Files == nil {
		return nil, 0, repository.ErrNotFound
	}
	body, err := s.Files.Open(files[i].StoragePath)
	return body, files[i].Size, err
}
