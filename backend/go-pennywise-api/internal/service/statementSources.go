package service

import (
	"cmp"
	"context"
	"math"
	"time"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils/narration"
)

// statementRecorder keeps the bank text of matched statement rows as their
// transactions' sources.
type statementRecorder struct {
	imports    statementStore
	reconciler *StatementReconciler
	sources    repository.TransactionSourceRepository
	tx         repository.DBTxn
}

// remove drops what a deleted statement recorded: it is no longer evidence for
// anything.
func (s *statementRecorder) remove(ctx context.Context, deleted *model.StatementImport) {
	if s.sources == nil {
		return
	}
	if err := s.sources.ReplaceStatementLines(ctx, deleted.BudgetID, deleted.ID, nil); err != nil {
		logger.Logger(ctx).Warn("statement sources not removed", "statementId", deleted.ID, "error", err)
	}
	s.rerecordOverlapping(ctx, deleted.BudgetID, deleted)
}

// rerecordOverlapping records again the sources of the other statements of
// deleted's accounts. A transaction keeps one statement line, and the last
// statement to record it owns it: removing deleted's lines can leave a
// transaction another statement still matches without its evidence.
func (s *statementRecorder) rerecordOverlapping(ctx context.Context, budgetID uuid.UUID, deleted *model.StatementImport) {
	accounts := map[uuid.UUID]bool{}
	for _, sec := range deleted.Sections {
		if sec.AccountID != nil {
			accounts[*sec.AccountID] = true
		}
	}
	if len(accounts) == 0 {
		return
	}
	others, err := s.imports.List(ctx, budgetID, statementListLimit)
	if err != nil {
		logger.Logger(ctx).Warn("statement sources not re-recorded", "statementId", deleted.ID, "error", err)
		return
	}
	for _, other := range others {
		if other.ID == deleted.ID || other.Status != model.StatementImportReady {
			continue
		}
		for _, acc := range other.AccountIDs {
			if accounts[acc] {
				s.record(ctx, other.ID)
				break
			}
		}
	}
}

// record links each matched statement row to its transaction as a
// STATEMENT_LINE source, replacing what this statement recorded before. A
// failure is logged, not returned: the statement itself is saved either way.
func (s *statementRecorder) record(ctx context.Context, id uuid.UUID) {
	if s.sources == nil {
		return
	}
	rec, err := s.reconciler.Reconcile(ctx, id)
	if err != nil || rec.Import.Status != model.StatementImportReady {
		if err != nil {
			logger.Logger(ctx).Warn("statement sources not recorded", "statementId", id, "error", err)
		}
		return
	}
	lines := statementLines(rec.Sections)
	err = s.tx.Do(ctx, func(ctx context.Context) error {
		return s.sources.ReplaceStatementLines(ctx, rec.Import.BudgetID, id, lines)
	})
	if err != nil {
		logger.Logger(ctx).Warn("statement sources not recorded", "statementId", id, "error", err)
		return
	}
	logger.Logger(ctx).Info("statement sources recorded", "statementId", id, "lines", len(lines))
}

// statementLines are the sources a reconciled statement gives its
// transactions. An exact match is recorded; so is any pair the user linked by
// hand, even when the amounts differ: they said the row is that transaction.
// A near match the matcher guessed isn't: the pair may be wrong.
func statementLines(sections []model.StatementSectionReconciliation) []model.StatementLineSource {
	var lines []model.StatementLineSource
	for _, section := range sections {
		hint := accountNumberSuffix(section.AccountNumber)
		for _, m := range section.Matched {
			if m.Kind != model.StatementMatchExact && !m.Linked {
				continue
			}
			line := statementLineSource(m, hint, section.Currency)
			lines = append(lines, line)
			// Transactions linked to the row with it (a booked difference)
			// come from the same statement line.
			for _, other := range m.Others {
				extra := line
				extra.TransactionID = other.ID
				lines = append(lines, extra)
			}
		}
	}
	return lines
}

// statementLineSource is the source m's rows give a transaction. A
// transaction keeps one statement line, so rows linked to it together
// (several EMI lines) are recorded as one: their text on a line each and
// their amounts added up.
func statementLineSource(m model.StatementMatch, accountHint, currency string) model.StatementLineSource {
	r := m.Row
	raw := statementRowText(r)
	amount := r.Amount
	isCredit := r.Direction == model.StatementCredit
	if len(m.OtherRows) > 0 {
		total := r.SignedAmount()
		for _, o := range m.OtherRows {
			raw += "\n" + statementRowText(o)
			total += o.SignedAmount()
		}
		amount = roundCents(math.Abs(total))
		if total != 0 {
			isCredit = total > 0
		}
	}
	direction := narration.Debit
	if isCredit {
		direction = narration.Credit
	}
	return model.StatementLineSource{
		TransactionID: m.Transaction.ID,
		RawText:       raw,
		Channel:       r.Channel,
		Merchant:      r.Merchant,
		VPA:           r.VPA,
		Ref:           r.Reference,
		AccountHint:   accountHint,
		Direction:     direction,
		Amount:        amount,
		Currency:      currency,
		OccurredOn:    r.Date,
		OccurredAt:    statementRowTime(r),
		RewardsPoints: r.RewardPoints,
	}
}

// statementRowTime is the row's date and printed time in the bank's zone, so
// a transaction made or matched from it shows when it happened. nil when the
// row printed no time.
func statementRowTime(r model.StatementRow) *time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04", r.Date+" "+r.Time, narration.BankZone)
	if err != nil {
		return nil
	}
	return &t
}

// statementRowText is the text a statement line printed, which its source is
// recorded with.
func statementRowText(r model.StatementRow) string {
	return cmp.Or(r.RawDescription, r.Description)
}
