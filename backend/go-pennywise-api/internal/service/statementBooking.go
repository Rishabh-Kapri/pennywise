package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// StatementBooking adds transactions to the ledger for a statement's rows.
type StatementBooking struct {
	*statementChanges
	ledger       statementLedger
	payees       repository.PayeesRepository
	transactions inTxCreator
	tx           repository.DBTxn
}

// missingRow is a statement row with no transaction yet.
type missingRow struct {
	row       model.StatementRow
	accountID *uuid.UUID
	hash      string
}

// missingRows are the statement's missing rows by ID, each with the hash that
// makes booking it twice a skip.
func missingRows(rec *model.StatementReconciliation) map[string]missingRow {
	missing := map[string]missingRow{}
	for _, section := range rec.Sections {
		for _, row := range section.Missing {
			missing[row.ID] = missingRow{row: row, accountID: section.AccountID}
		}
		if section.AccountID == nil {
			continue
		}
		// Hash over every row of the section, not only the missing ones, so
		// the occurrence count of identical rows is stable between calls.
		occurrences := map[string]int{}
		for _, row := range rec.Import.Sections[section.Index].Rows {
			key := statementRowKey(*section.AccountID, row)
			if m, ok := missing[row.ID]; ok {
				m.hash = statementRowHash(key, occurrences[key])
				missing[row.ID] = m
			}
			occurrences[key]++
		}
	}
	return missing
}

// CreateMissing creates ledger transactions for the chosen statement rows, as
// UNAPPROVED so they land in the normal review flow. Each row is checked
// against a fresh reconciliation first — a row that has gained a match since
// the page loaded is skipped — and inserted in its own database transaction,
// so one bad row does not undo the rest. A dedupe hash derived from the row
// makes a double submit (or an overlapping statement) a skip, not a duplicate.
func (s *StatementBooking) CreateMissing(
	ctx context.Context,
	id uuid.UUID,
	req model.StatementCreateReq,
) (*model.StatementCreateResult, error) {
	budgetID := utils.MustBudgetID(ctx)
	if len(req.Items) == 0 {
		return nil, errs.New(errs.CodeInvalidArgument, "no rows selected")
	}

	// Transactions created after this weren't in the reconciliation below,
	// so each row checks for them again under the dedupe lock.
	snapshot := time.Now()
	rec, err := s.reconciler.Reconcile(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := checkStatementReady(&rec.Import); err != nil {
		return nil, err
	}

	missing := missingRows(rec)
	payeeByName, err := payeesByName(ctx, s.payees, budgetID)
	if err != nil {
		return nil, err
	}

	result := &model.StatementCreateResult{
		Created: []uuid.UUID{},
		Skipped: []string{},
		Failed:  []model.StatementCreateFailure{},
	}
	batch := make(map[uuid.UUID]bool, len(req.Items))
	for _, item := range req.Items {
		m, ok := missing[item.RowID]
		if !ok {
			result.Skipped = append(result.Skipped, item.RowID)
			continue
		}
		if m.accountID == nil {
			result.Failed = append(result.Failed, model.StatementCreateFailure{
				RowID: item.RowID, Error: "choose the account this section belongs to first",
			})
			continue
		}

		created, err := s.createFromRow(ctx, budgetID, m, item, payeeByName, snapshot, batch)
		switch {
		case err == nil && created != nil:
			delete(missing, item.RowID)
			batch[*created] = true
			result.Created = append(result.Created, *created)
		case err == nil || isUniqueViolation(err):
			result.Skipped = append(result.Skipped, item.RowID)
		default:
			result.Failed = append(result.Failed, model.StatementCreateFailure{RowID: item.RowID, Error: err.Error()})
		}
	}
	if len(result.Created) > 0 {
		s.recorder.record(ctx, id)
	}
	return result, nil
}

func (s *StatementBooking) createFromRow(
	ctx context.Context,
	budgetID uuid.UUID,
	missing missingRow,
	item model.StatementCreateItem,
	payeeByName map[string]uuid.UUID,
	snapshot time.Time,
	batch map[uuid.UUID]bool,
) (*uuid.UUID, error) {
	row, accountID := missing.row, *missing.accountID
	var createdID *uuid.UUID
	var newPayee *model.Payee
	err := write(WithAuditSource(ctx, "STATEMENT"), s.tx, "STATEMENT_IMPORT", func(ctx context.Context) error {
		createdID, newPayee = nil, nil
		if arrived, err := s.ledger.lockAndCheck(ctx, budgetID, accountID, row, snapshot, batch); err != nil {
			return err
		} else if arrived {
			return nil // skipped: reconcile again to see the match
		}
		payeeID, created, err := statementPayee(ctx, s.payees, budgetID, row, item, payeeByName)
		if err != nil {
			return err
		}
		newPayee = created
		// The narration isn't the user's note: the statement line is kept as
		// the transaction's source (statementRecorder) once it matches the row.
		// raw_bank_text keeps it too, for learning when the user approves.
		description := row.Description
		txn := model.Transaction{
			BudgetID:    budgetID,
			Date:        model.Date(row.Date),
			AccountID:   &accountID,
			PayeeID:     &payeeID,
			CategoryID:  item.CategoryID,
			Amount:      row.SignedAmount(),
			Note:        strings.TrimSpace(item.Note),
			Status:      model.TransactionStatusUnapproved,
			RawBankText: &description,
			TagIDs:      []uuid.UUID{},
		}
		if missing.hash != "" {
			txn.DedupeHash = &missing.hash
		}
		txns, err := s.transactions.CreateInTx(ctx, txn)
		if err != nil {
			return err
		}
		createdID = &txns[0].ID
		return nil
	})
	if err != nil {
		return nil, err
	}
	// Remembered only once committed, so later rows with the same name reuse
	// it; a rolled-back payee would otherwise poison every later row.
	if newPayee != nil {
		payeeByName[strings.ToLower(newPayee.Name)] = newPayee.ID
	}
	return createdID, nil
}

// AddDifference books what a linked row's transactions are short of the row
// as a new unapproved transaction, linked to the row too.
func (s *StatementBooking) AddDifference(
	ctx context.Context,
	id uuid.UUID,
	rowID string,
	req model.StatementDifferenceReq,
) (*model.StatementReconciliation, error) {
	budgetID := utils.MustBudgetID(ctx)
	rec, err := s.reconciler.Reconcile(ctx, id)
	if err != nil {
		return nil, err
	}
	imp := &rec.Import
	si, ri, err := findRow(imp, rowID)
	if err != nil {
		return nil, err
	}
	var match *model.StatementMatch
	for i := range rec.Sections[si].Matched {
		if m := &rec.Sections[si].Matched[i]; m.Row.ID == rowID && m.Linked {
			match = m
		}
	}
	if match == nil || match.Difference == 0 || imp.Sections[si].AccountID == nil {
		return nil, errs.New(errs.CodeInvalidArgument, "that row is not linked to a transaction with a different amount")
	}

	row := imp.Sections[si].Rows[ri]
	payeeByName, err := payeesByName(ctx, s.payees, budgetID)
	if err != nil {
		return nil, err
	}

	// A later call finds no difference left and is refused above.
	var createdID uuid.UUID
	err = write(WithAuditSource(ctx, "STATEMENT"), s.tx, "STATEMENT_IMPORT", func(ctx context.Context) error {
		item := model.StatementCreateItem{RowID: rowID, PayeeID: req.PayeeID, PayeeName: req.PayeeName}
		payeeID, _, err := statementPayee(ctx, s.payees, budgetID, row, item, payeeByName)
		if err != nil {
			return err
		}
		// No note: the statement line is recorded as its source once the row
		// adds up (statementRecorder), like the transaction it tops up.
		txns, err := s.transactions.CreateInTx(ctx, model.Transaction{
			BudgetID:   budgetID,
			Date:       model.Date(row.Date),
			AccountID:  imp.Sections[si].AccountID,
			PayeeID:    &payeeID,
			CategoryID: req.CategoryID,
			Amount:     match.Difference,
			Status:     model.TransactionStatusUnapproved,
			TagIDs:     []uuid.UUID{},
		})
		if err != nil {
			return err
		}
		createdID = txns[0].ID
		// Linking it is in the same transaction, over the version this call
		// loaded: a second call racing this one fails here and its
		// transaction is rolled back, so the gap is booked once.
		linked := append([]uuid.UUID{}, row.LinkedTransactionIDs...)
		imp.Sections[si].Rows[ri].LinkedTransactionIDs = append(linked, createdID)
		return s.imports.saveSections(ctx, budgetID, id, imp)
	})
	if err != nil {
		return nil, err
	}
	s.recorder.record(ctx, id)
	return s.reconciler.Reconcile(ctx, id)
}

func statementRowKey(accountID uuid.UUID, row model.StatementRow) string {
	return fmt.Sprintf("%s|%s|%.2f|%s", accountID, row.Date, row.SignedAmount(), strings.ToLower(row.Description))
}

func statementRowHash(key string, occurrence int) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("statement|%s|%d", key, occurrence)))
	return "stmt:" + hex.EncodeToString(sum[:16])
}
