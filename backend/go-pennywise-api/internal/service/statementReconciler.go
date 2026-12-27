package service

import (
	"context"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// StatementReconciler compares a statement with the ledger as it is now.
type StatementReconciler struct {
	imports statementStore
	jobs    *StatementJobs
	ledger  statementLedger
	// sources remembers what earlier statements' lines were filed under.
	sources repository.TransactionSourceRepository
	// emis tells which EMI lines are booked as they post. Nil sets them all aside.
	emis repository.EMIPlanRepository
}

// Reconcile compares each section with its account's ledger as it is now.
func (s *StatementReconciler) Reconcile(ctx context.Context, id uuid.UUID) (*model.StatementReconciliation, error) {
	budgetID := utils.MustBudgetID(ctx)
	imp, err := s.imports.load(ctx, budgetID, id)
	if err != nil {
		return nil, err
	}
	s.jobs.apply(ctx, imp)
	if imp.Status != model.StatementImportReady {
		return &model.StatementReconciliation{Import: *imp, Sections: []model.StatementSectionReconciliation{}}, nil
	}
	names, err := s.ledger.names(ctx, budgetID)
	if err != nil {
		return nil, err
	}
	result, err := s.reconcileImport(ctx, budgetID, imp, names)
	if err != nil {
		return nil, err
	}
	suggestFromPast(ctx, s.sources, budgetID, result, names)
	return result, nil
}

// reconcileImport is Reconcile for a ready import, with the budget's names
// already loaded.
func (s *StatementReconciler) reconcileImport(
	ctx context.Context,
	budgetID uuid.UUID,
	imp *model.StatementImport,
	names *ledgerNameIndex,
) (*model.StatementReconciliation, error) {
	result := &model.StatementReconciliation{Import: *imp, Sections: []model.StatementSectionReconciliation{}}
	used := map[uuid.UUID]bool{} // sections of one account share its transactions
	for i, section := range imp.Sections {
		rec := describeSection(i, section)
		var posted []model.PostedEMI
		var err error
		if s.emis != nil && section.AccountID != nil {
			if posted, err = s.emis.PostedEMIs(ctx, budgetID, *section.AccountID); err != nil {
				return nil, err
			}
		}
		rec.Missing, rec.Covered = splitCoveredRows(section, posted)

		if section.AccountID != nil && rec.PeriodStart != "" {
			rec.AccountName = names.accounts[*section.AccountID]
			txns, err := s.ledger.window(ctx, budgetID, *section.AccountID, rec.PeriodStart, rec.PeriodEnd, names)
			if err != nil {
				return nil, err
			}
			start := ledgerPeriodStart(section, rec.PeriodStart, rec.PeriodEnd)
			rec.Matched, rec.Missing, rec.LedgerOnly = reconcileStatementRows(
				rec.Missing, txns, start, rec.PeriodEnd, used,
			)
			rec.LedgerOnly, rec.SetAside = splitSetAside(rec.LedgerOnly, section.SetAside)
			rec.Findings = statementFindings(rec, section)
		}
		for j := range rec.Missing {
			if kind := rec.Missing[j].ChargeKind; kind != "" {
				rec.Missing[j].SuggestedCategoryID = chargeCategory(kind, names.pickable)
			}
		}
		result.Sections = append(result.Sections, rec)
	}
	return result, nil
}

// describeSection is what a section says by itself, before it's compared with
// the ledger.
func describeSection(index int, section model.StatementSection) model.StatementSectionReconciliation {
	start, end := statementPeriod(section)
	return model.StatementSectionReconciliation{
		StatementSection:   section,
		Index:              index,
		PeriodStart:        start,
		PeriodEnd:          end,
		BalanceCheck:       statementBalanceCheck(section),
		RewardPointsOnRows: rowRewardPoints(section.Rows),
		Charges:            statementCharges(section.Rows),
		Cashback:           statementCashback(section.Rows),
		RowCount:           len(section.Rows),
		Matched:            []model.StatementMatch{},
		LedgerOnly:         []model.StatementLedgerTxn{},
		SetAside:           []model.StatementLedgerTxn{},
	}
}

// partition splits items into those that are in and the rest, never nil.
func partition[T any](items []T, in func(T) bool) (yes, no []T) {
	yes, no = []T{}, []T{}
	for _, item := range items {
		if in(item) {
			yes = append(yes, item)
		} else {
			no = append(no, item)
		}
	}
	return yes, no
}

// splitCoveredRows sets EMI instalments aside before matching: the purchase
// they pay off is already in the budget. One the user linked is matched, and
// so are those of a purchase its conversion credit cancelled.
func splitCoveredRows(
	section model.StatementSection,
	posted []model.PostedEMI,
) (matchable, covered []model.StatementRow) {
	rows := slices.Clone(section.Rows)
	for i := range rows {
		// Classified again so imports saved under older rules read the
		// same as new ones; it's only text matching.
		classifyStatementRow(&rows[i], section.Kind == model.StatementKindCard)
		stripEMIOffer(&rows[i])
	}
	return partition(rows, func(r model.StatementRow) bool { return !setAsideAsEMI(r) || postedEMI(r, posted) })
}

// ledgerPeriodStart is where a section's "not on the statement" list starts.
// A card's printed cycle often names the previous statement's date as its
// first day ("3 Apr – 3 May"), a day that statement already billed: unless a
// row of this one is dated that day, the list starts the day after, so a
// monthly EMI on the 3rd isn't listed twice.
func ledgerPeriodStart(section model.StatementSection, start, end string) string {
	from, err1 := time.Parse(time.DateOnly, start)
	to, err2 := time.Parse(time.DateOnly, end)
	if section.Kind != model.StatementKindCard || start == end || err1 != nil || err2 != nil ||
		from.Day() != to.Day() ||
		slices.ContainsFunc(section.Rows, func(r model.StatementRow) bool { return r.Date == start }) {
		return start
	}
	return addDays(start, 1)
}

// splitSetAside moves the transactions the user set aside out of Not on
// statement. One set aside that a row matches now stays matched.
func splitSetAside(
	ledgerOnly []model.StatementLedgerTxn,
	aside []uuid.UUID,
) (kept, setAside []model.StatementLedgerTxn) {
	return partition(ledgerOnly, func(t model.StatementLedgerTxn) bool { return !slices.Contains(aside, t.ID) })
}
