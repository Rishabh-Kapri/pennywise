package service

import (
	"context"
	"errors"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// StatementExtraction saves what cipher read from a statement.
type StatementExtraction struct {
	imports  statementStore
	accounts repository.AccountRepository
	recorder *statementRecorder
}

// Save is the statement.save job: it saves what cipher read onto the import
// and maps its sections to accounts.
func (s *StatementExtraction) Save(ctx context.Context, p model.StatementSavePayload) error {
	budgetID := utils.MustBudgetID(ctx)
	imp, err := s.imports.load(ctx, budgetID, p.ImportID)
	if errors.Is(err, ErrStatementNotFound) {
		// Deleted while it was read, or its row was never saved.
		logger.Logger(ctx).Info("statement import gone, rows not saved", "statementId", p.ImportID)
		return nil
	}
	if err != nil {
		return err
	}
	if imp.Status != model.StatementImportProcessing {
		return nil
	}

	sections, dropped := cleanStatementSections(p.Sections)
	if len(sections) == 0 {
		return s.imports.Fail(ctx, imp.ID, "no transactions were found in this statement")
	}
	// The account whose saved password opened the PDF stands in for one
	// picked at upload.
	if imp.DefaultAccountID == nil && p.OpenedWith != nil {
		imp.DefaultAccountID = p.OpenedWith
	}
	s.autoMapAccounts(ctx, *imp, sections)
	if err := s.imports.Complete(ctx, imp.ID, sections, dropped); err != nil {
		return err
	}
	s.recorder.record(ctx, imp.ID)
	return nil
}

// autoMapAccounts points each section at a ledger account: by the account
// number's last four digits (accounts.suffix), else the account chosen at
// upload — for a single-section statement always, otherwise only when exactly
// one section is still unmapped, since guessing between several would be
// worse than asking.
func (s *StatementExtraction) autoMapAccounts(
	ctx context.Context,
	imp model.StatementImport,
	sections []model.StatementSection,
) {
	// The printed number wins over the account picked at upload: a statement
	// says which card it is, a dropdown can be left on the wrong one.
	unmapped := []int{}
	for i := range sections {
		if suffix := accountNumberSuffix(sections[i].AccountNumber); suffix != "" {
			if acc, err := s.accounts.GetBySuffix(ctx, imp.BudgetID, suffix); err == nil && acc != nil {
				id := acc.ID
				sections[i].AccountID = &id
				continue
			}
		}
		unmapped = append(unmapped, i)
	}
	if len(unmapped) == 1 && imp.DefaultAccountID != nil {
		sections[unmapped[0]].AccountID = imp.DefaultAccountID
	}
}
