package service

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// fillProgress reconciles each ready import in the list to count where its
// rows stand. List rows carry no sections, so each import is loaded again. A
// failure leaves that import without progress; the list still loads.
func (s *StatementReconciler) fillProgress(ctx context.Context, imports []model.StatementImport) {
	budgetID := utils.MustBudgetID(ctx)
	var names *ledgerNameIndex
	for i := range imports {
		if imports[i].Status != model.StatementImportReady {
			continue
		}
		if names == nil {
			var err error
			if names, err = s.ledger.names(ctx, budgetID); err != nil {
				logger.Logger(ctx).Warn("statement progress not counted", "error", err)
				return
			}
		}
		imp, err := s.imports.load(ctx, budgetID, imports[i].ID)
		if err != nil {
			logger.Logger(ctx).Warn("statement progress not counted", "statementId", imports[i].ID, "error", err)
			continue
		}
		rec, err := s.reconcileImport(ctx, budgetID, imp, names)
		if err != nil {
			logger.Logger(ctx).Warn("statement progress not counted", "statementId", imports[i].ID, "error", err)
			continue
		}
		imports[i].Progress = statementProgress(rec.Sections, imp.DroppedRows)
	}
}

func statementProgress(sections []model.StatementSectionReconciliation, droppedRows int) *model.StatementProgress {
	p := &model.StatementProgress{}
	settled := droppedRows == 0
	for _, sec := range sections {
		if sec.AccountID == nil {
			p.Unmapped++
		}
		p.Missing += len(sec.Missing)
		p.Matched += len(sec.Matched)
		p.LedgerOnly += len(sec.LedgerOnly)
		p.Covered += len(sec.Covered)
		if sec.BalanceCheck != nil && !sec.BalanceCheck.OK {
			settled = false
		}
		for _, m := range sec.Matched {
			if m.Kind == model.StatementMatchAmountDiffers {
				settled = false
			}
		}
	}
	p.Reconciled = settled && len(sections) > 0 && p.Unmapped == 0 && p.Missing == 0 && p.LedgerOnly == 0
	return p
}
