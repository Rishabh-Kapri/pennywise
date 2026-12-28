package service

import (
	"context"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// statementChanges saves an edited import and reconciles it again.
type statementChanges struct {
	imports    statementStore
	reconciler *StatementReconciler
	recorder   *statementRecorder
}

// change edits an import's sections and reconciles it again. Nothing is saved
// when edit reports that nothing changed.
func (s *statementChanges) change(
	ctx context.Context,
	id uuid.UUID,
	edit func(imp *model.StatementImport) (changed bool, err error),
) (*model.StatementReconciliation, error) {
	budgetID := utils.MustBudgetID(ctx)
	imp, err := s.imports.load(ctx, budgetID, id)
	if err != nil {
		return nil, err
	}
	changed, err := edit(imp)
	if err != nil {
		return nil, err
	}
	if changed {
		return s.save(ctx, budgetID, id, imp)
	}
	return s.reconciler.Reconcile(ctx, id)
}

func (s *statementChanges) save(
	ctx context.Context,
	budgetID, id uuid.UUID,
	imp *model.StatementImport,
) (*model.StatementReconciliation, error) {
	if err := s.imports.saveSections(ctx, budgetID, id, imp); err != nil {
		return nil, err
	}
	s.recorder.record(ctx, id)
	return s.reconciler.Reconcile(ctx, id)
}

// StatementEditor corrects what was read from a statement.
type StatementEditor struct {
	*statementChanges
	accounts repository.AccountRepository
}

func (s *StatementEditor) SetSectionAccount(
	ctx context.Context,
	id uuid.UUID,
	section int,
	accountID *uuid.UUID,
) (*model.StatementReconciliation, error) {
	return s.change(ctx, id, func(imp *model.StatementImport) (bool, error) {
		sec, err := statementSection(imp, section)
		if err != nil {
			return false, err
		}
		if accountID != nil {
			if _, err := s.accounts.GetById(ctx, utils.MustBudgetID(ctx), *accountID); err != nil {
				return false, errs.New(errs.CodeInvalidArgument, "account not found")
			}
		}
		sec.AccountID = accountID
		return true, nil
	})
}

// EditRow corrects a row read wrong, keeping what was read the first time;
// RevertRow puts that back.
func (s *StatementEditor) EditRow(
	ctx context.Context,
	id uuid.UUID,
	rowID string,
	req model.StatementRowEditReq,
) (*model.StatementReconciliation, error) {
	return s.change(ctx, id, func(imp *model.StatementImport) (bool, error) {
		if err := checkStatementReady(imp); err != nil {
			return false, err
		}
		si, ri, err := findRow(imp, rowID)
		if err != nil {
			return false, err
		}
		row := &imp.Sections[si].Rows[ri]
		original := readValues(*row)
		if req.Time != nil {
			t := strings.TrimSpace(*req.Time)
			if t != "" && model.ParseStatementTime(t) == "" {
				return false, errs.New(errs.CodeInvalidArgument, "time must be HH:MM")
			}
			row.Time = model.ParseStatementTime(t)
		}
		if req.Date != nil {
			d, err := time.Parse("2006-01-02", strings.TrimSpace(*req.Date))
			if err != nil {
				return false, errs.New(errs.CodeInvalidArgument, "date must be YYYY-MM-DD")
			}
			row.Date = d.Format("2006-01-02")
		}
		if req.Description != nil {
			desc := strings.TrimSpace(*req.Description)
			if desc == "" {
				return false, errs.New(errs.CodeInvalidArgument, "the description can't be empty")
			}
			row.Description = desc
		}
		if req.Amount != nil {
			if *req.Amount <= 0 || math.IsInf(*req.Amount, 0) || math.IsNaN(*req.Amount) {
				return false, errs.New(errs.CodeInvalidArgument, "the amount must be more than 0; set the direction for money in or out")
			}
			row.Amount = roundCents(*req.Amount)
		}
		if req.Direction != nil {
			if *req.Direction != model.StatementDebit && *req.Direction != model.StatementCredit {
				return false, errs.New(errs.CodeInvalidArgument, "direction must be debit or credit")
			}
			row.Direction = *req.Direction
		}
		if readValues(*row) == original {
			return false, nil
		}
		// The first edit keeps what was read; later ones keep that too.
		if row.Edited == nil {
			row.Edited = &original
		}
		return true, nil
	})
}

func readValues(r model.StatementRow) model.StatementRowOriginal {
	return model.StatementRowOriginal{
		Date: r.Date, Time: r.Time, Description: r.Description, Amount: r.Amount, Direction: r.Direction,
	}
}

func (s *StatementEditor) RevertRow(
	ctx context.Context,
	id uuid.UUID,
	rowID string,
) (*model.StatementReconciliation, error) {
	return s.change(ctx, id, func(imp *model.StatementImport) (bool, error) {
		si, ri, err := findRow(imp, rowID)
		if err != nil {
			return false, err
		}
		row := &imp.Sections[si].Rows[ri]
		if row.Edited == nil {
			return false, nil
		}
		row.Date, row.Time, row.Description = row.Edited.Date, row.Edited.Time, row.Edited.Description
		row.Amount, row.Direction = row.Edited.Amount, row.Edited.Direction
		row.Edited = nil
		return true, nil
	})
}

// SetRowEMI records whether a row is part of an EMI the budget already paid
// for, over what its text suggested; nil goes back to the text.
func (s *StatementEditor) SetRowEMI(
	ctx context.Context,
	id uuid.UUID,
	rowID string,
	emi *bool,
) (*model.StatementReconciliation, error) {
	return s.change(ctx, id, func(imp *model.StatementImport) (bool, error) {
		if err := checkStatementReady(imp); err != nil {
			return false, err
		}
		si, ri, err := findRow(imp, rowID)
		if err != nil {
			return false, err
		}
		row := &imp.Sections[si].Rows[ri]
		row.EMIOverride = emi
		if emi != nil && *emi {
			// set aside: a link would pair it with something it doesn't pay for
			row.LinkedTransactionIDs = nil
		}
		return true, nil
	})
}

// SetAside takes a ledger transaction off a section's Not on statement list
// (another month's, or the wrong account's); false puts it back.
func (s *StatementEditor) SetAside(
	ctx context.Context,
	id uuid.UUID,
	section int,
	txnID uuid.UUID,
	aside bool,
) (*model.StatementReconciliation, error) {
	budgetID := utils.MustBudgetID(ctx)
	imp, err := s.imports.load(ctx, budgetID, id)
	if err != nil {
		return nil, err
	}
	if err := checkStatementReady(imp); err != nil {
		return nil, err
	}
	sec, err := statementSection(imp, section)
	if err != nil {
		return nil, err
	}
	sec.SetAside = slices.DeleteFunc(sec.SetAside, func(t uuid.UUID) bool { return t == txnID })
	if aside {
		sec.SetAside = append(sec.SetAside, txnID)
	}
	if len(sec.SetAside) == 0 {
		sec.SetAside = nil
	}
	if err := s.imports.saveSections(ctx, budgetID, id, imp); err != nil {
		return nil, err
	}
	return s.reconciler.Reconcile(ctx, id)
}
