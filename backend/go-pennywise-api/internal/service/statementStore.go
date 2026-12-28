package service

import (
	"context"
	"errors"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

var (
	ErrStatementNotFound = errors.New("statement not found")
	ErrStatementNoFile   = errors.New("statement has no file")
	// ErrStatementChanged: another edit saved first. Nothing was changed;
	// reload and try again.
	ErrStatementChanged = errors.New("the statement changed while you were editing it; reload and try again")
	// ErrStatementNotReady is returned for a statement that hasn't been read
	// yet, or failed: there are no rows to draw.
	ErrStatementNotReady = errors.New("statement has not been read yet")
)

// statementStore is the repository of statement imports, with its errors in
// the statement services' terms.
type statementStore struct {
	repository.StatementImportRepository
}

func (s statementStore) load(ctx context.Context, budgetID, id uuid.UUID) (*model.StatementImport, error) {
	imp, err := s.GetByID(ctx, budgetID, id)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, ErrStatementNotFound
	}
	return imp, err
}

// loadOwn is load for the statement's own file and row, which only the person
// who imported it may open or change.
func (s statementStore) loadOwn(ctx context.Context, budgetID, id uuid.UUID) (*model.StatementImport, error) {
	imp, err := s.load(ctx, budgetID, id)
	if err == nil && !access(ctx).statement(imp.ImportedBy) {
		return nil, ErrStatementNotFound
	}
	return imp, err
}

// saveSections writes imp's sections over the version it was loaded at.
func (s statementStore) saveSections(ctx context.Context, budgetID, id uuid.UUID, imp *model.StatementImport) error {
	err := s.UpdateSections(ctx, budgetID, id, imp.Version, imp.Sections)
	if errors.Is(err, repository.ErrStale) {
		return ErrStatementChanged
	}
	return err
}

func checkStatementReady(imp *model.StatementImport) error {
	if imp.Status != model.StatementImportReady {
		return errs.New(errs.CodeInvalidArgument, "statement is not ready")
	}
	return nil
}

func statementSection(imp *model.StatementImport, section int) (*model.StatementSection, error) {
	if section < 0 || section >= len(imp.Sections) {
		return nil, errs.New(errs.CodeInvalidArgument, "section %d does not exist", section)
	}
	return &imp.Sections[section], nil
}

// findRow returns the section and index of the row with rowID.
func findRow(imp *model.StatementImport, rowID string) (section, row int, err error) {
	for i := range imp.Sections {
		for j := range imp.Sections[i].Rows {
			if imp.Sections[i].Rows[j].ID == rowID {
				return i, j, nil
			}
		}
	}
	return 0, 0, errs.New(errs.CodeInvalidArgument, "row %s is not on this statement", rowID)
}
