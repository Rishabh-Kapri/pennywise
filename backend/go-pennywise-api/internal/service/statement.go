package service

import (
	"context"
	"errors"
	"io"
	"os"
	"time"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/storage"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

const statementListLimit = 50

// StatementImports lists, opens and deletes the uploaded statements.
type StatementImports struct {
	imports    statementStore
	accounts   repository.AccountRepository
	files      storage.Store
	jobs       *StatementJobs
	reconciler *StatementReconciler
	recorder   *statementRecorder
}

func (s *StatementImports) List(ctx context.Context) ([]model.StatementImport, error) {
	imports, err := s.imports.List(ctx, utils.MustBudgetID(ctx), statementListLimit)
	if err != nil {
		return nil, err
	}
	for i := range imports {
		s.jobs.apply(ctx, &imports[i])
	}
	s.reconciler.fillProgress(ctx, imports)
	return imports, nil
}

func (s *StatementImports) Delete(ctx context.Context, id uuid.UUID) error {
	budgetID := utils.MustBudgetID(ctx)
	imp, err := s.imports.loadOwn(ctx, budgetID, id)
	if err != nil {
		return err
	}
	err = s.imports.Delete(ctx, budgetID, id)
	if errors.Is(err, repository.ErrNotFound) {
		return ErrStatementNotFound
	}
	if err != nil {
		return err
	}
	deleteStatementFile(ctx, s.files, imp.FilePath)
	s.recorder.remove(ctx, imp)
	return nil
}

// File opens the uploaded PDF. ErrStatementNoFile when the import has none
// (uploaded before PDFs were kept).
func (s *StatementImports) File(ctx context.Context, id uuid.UUID) (*model.StatementImport, io.ReadSeekCloser, error) {
	imp, err := s.imports.loadOwn(ctx, utils.MustBudgetID(ctx), id)
	if err != nil {
		return nil, nil, err
	}
	if imp.FilePath == "" {
		return nil, nil, ErrStatementNoFile
	}
	f, err := s.files.Open(imp.FilePath)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, ErrStatementNoFile
	}
	if err != nil {
		return nil, nil, errs.Wrap(errs.CodeInternalError, "error opening statement", err)
	}
	return imp, f, nil
}

// RenderPDF draws what was read from a statement as a PDF: the summary of each
// section and its rows in date order. It is how a bank's CSV export is viewed,
// and works the same for a PDF statement. Nothing is stored.
func (s *StatementImports) RenderPDF(ctx context.Context, id uuid.UUID) (*model.StatementImport, []byte, error) {
	budgetID := utils.MustBudgetID(ctx)
	imp, err := s.imports.loadOwn(ctx, budgetID, id)
	if err != nil {
		return nil, nil, err
	}
	if imp.Status != model.StatementImportReady {
		return nil, nil, ErrStatementNotReady
	}
	names := map[uuid.UUID]string{}
	for _, section := range imp.Sections {
		if section.AccountID == nil {
			continue
		}
		if _, ok := names[*section.AccountID]; ok {
			continue
		}
		if acc, err := s.accounts.GetById(ctx, budgetID, *section.AccountID); err == nil && acc != nil {
			names[*section.AccountID] = acc.Name
		}
	}
	data, err := buildStatementPDF(imp, names, time.Now())
	if err != nil {
		return nil, nil, err
	}
	return imp, data, nil
}

// deleteStatementFile removes a stored PDF. A failure is only logged: the row is
// already gone or never written, and an orphaned file harms nothing.
func deleteStatementFile(ctx context.Context, files storage.Store, filePath string) {
	if filePath == "" {
		return
	}
	if err := files.Delete(filePath); err != nil {
		logger.Logger(ctx).Warn("statement file not deleted", "path", filePath, "error", err)
	}
}
