package service

import (
	"context"
	"slices"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// StatementLinks pairs statement rows with transactions by hand.
type StatementLinks struct {
	*statementChanges
}

// Link links every row to every transaction, beside any links they have: one
// transaction paying several rows (EMI lines), or one row paid by several. The
// rows must be in one section.
func (s *StatementLinks) Link(
	ctx context.Context,
	id uuid.UUID,
	rowIDs []string,
	txnIDs []uuid.UUID,
) (*model.StatementReconciliation, error) {
	budgetID := utils.MustBudgetID(ctx)
	if len(rowIDs) == 0 || len(txnIDs) == 0 {
		return nil, errs.New(errs.CodeInvalidArgument, "pick at least one row and one transaction")
	}
	rec, err := s.reconciler.Reconcile(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := checkStatementReady(&rec.Import); err != nil {
		return nil, err
	}
	imp := &rec.Import
	si := -1
	rowIdx := make([]int, 0, len(rowIDs))
	for _, rowID := range rowIDs {
		sec, ri, err := findRow(imp, rowID)
		if err != nil {
			return nil, err
		}
		if si >= 0 && sec != si {
			return nil, errs.New(errs.CodeInvalidArgument, "the rows are on different accounts of the statement")
		}
		si = sec
		rowIdx = append(rowIdx, ri)
	}
	if imp.Sections[si].AccountID == nil {
		return nil, errs.New(errs.CodeInvalidArgument, "choose the account this section belongs to first")
	}

	// Only transactions the page shows: the section's account's in the
	// statement's window. One matched to another row moves to these; one
	// linked to another row joins its group.
	section := rec.Sections[si]
	offered := map[uuid.UUID]bool{}
	for _, t := range section.LedgerOnly {
		offered[t.ID] = true
	}
	for _, m := range section.Matched {
		offered[m.Transaction.ID] = true
		for _, o := range m.Others {
			offered[o.ID] = true
		}
	}
	for _, txnID := range txnIDs {
		if !offered[txnID] {
			return nil, errs.New(errs.CodeInvalidArgument,
				"a transaction isn't one of this account's transactions for the statement's period")
		}
	}
	for _, ri := range rowIdx {
		row := &imp.Sections[si].Rows[ri]
		for _, txnID := range txnIDs {
			if !slices.Contains(row.LinkedTransactionIDs, txnID) {
				row.LinkedTransactionIDs = append(row.LinkedTransactionIDs, txnID)
			}
		}
	}
	return s.save(ctx, budgetID, id, imp)
}

// Unlink removes all of a row's links.
func (s *StatementLinks) Unlink(
	ctx context.Context,
	id uuid.UUID,
	rowID string,
) (*model.StatementReconciliation, error) {
	return s.change(ctx, id, func(imp *model.StatementImport) (bool, error) {
		si, ri, err := findRow(imp, rowID)
		if err != nil {
			return false, err
		}
		// The row's group goes with it: every row sharing one of its linked
		// transactions, and the rows sharing theirs.
		rows := imp.Sections[si].Rows
		group := slices.Clone(rows[ri].LinkedTransactionIDs)
		cleared := false
		for grew := true; grew; {
			grew = false
			for k := range rows {
				linked := rows[k].LinkedTransactionIDs
				inGroup := func(t uuid.UUID) bool { return slices.Contains(group, t) }
				if !slices.ContainsFunc(linked, inGroup) {
					continue
				}
				group = append(group, linked...)
				rows[k].LinkedTransactionIDs = nil
				grew, cleared = true, true
			}
		}
		return cleared, nil
	})
}
