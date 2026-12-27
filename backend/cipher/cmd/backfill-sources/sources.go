package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils/narration"
)

// txnRow is a transaction that has bank text.
type txnRow struct {
	ID         uuid.UUID
	BudgetID   uuid.UUID
	RawText    string
	PayeeID    *uuid.UUID
	CategoryID *uuid.UUID
	Date       string
	// CardAccount: the transaction is on a credit card account.
	CardAccount bool
	// Statement is the statement import row this transaction was created
	// from, nil for emails.
	Statement *statementRow
}

// statementRow is one row of a statement import (statement_imports.sections),
// the columns the bank printed next to the narration.
type statementRow struct {
	ImportID      uuid.UUID
	Amount        string
	Direction     string // "debit" / "credit"
	Date          string // YYYY-MM-DD
	Currency      string
	AccountNumber string
}

type parsedTxn struct {
	txnRow
	narration.Parsed
}

func loadTransactions(ctx context.Context, tx pgx.Tx, budgetID *uuid.UUID) ([]txnRow, error) {
	rows, err := tx.Query(ctx, `
		SELECT t.id, t.budget_id, t.raw_bank_text, t.payee_id, t.category_id, t.date,
		       a.type = 'creditCard',
		       st.import_id, st.amount, st.direction, st.date, st.currency, st.account_number
		FROM transactions t
		JOIN accounts a ON a.id = t.account_id
		-- The statement row this transaction was imported from: same account,
		-- date, narration and amount.
		LEFT JOIN LATERAL (
			SELECT si.id AS import_id,
			       r->>'amount' AS amount, r->>'direction' AS direction, r->>'date' AS date,
			       sec->>'currency' AS currency, sec->>'accountNumber' AS account_number
			FROM statement_imports si,
			     jsonb_array_elements(si.sections) sec,
			     jsonb_array_elements(sec->'rows') r
			WHERE si.budget_id = t.budget_id AND si.deleted = FALSE
			  AND sec->>'accountId' = t.account_id::text
			  AND r->>'date' = t.date
			  AND r->>'description' = t.raw_bank_text
			  AND jsonb_typeof(r->'amount') = 'number'
			  AND (r->>'amount')::numeric = abs(t.amount)
			ORDER BY si.created_at DESC
			LIMIT 1
		) st ON TRUE
		WHERE t.deleted = FALSE
		  AND t.raw_bank_text IS NOT NULL AND btrim(t.raw_bank_text) <> ''
		  -- The live pipeline's sources aren't ours to re-parse.
		  AND NOT EXISTS (
			SELECT 1 FROM transaction_sources own
			WHERE own.transaction_id = t.id AND own.origin = 'PIPELINE'
		  )
		  AND ($1::uuid IS NULL OR t.budget_id = $1)
		ORDER BY t.budget_id, t.date, t.id`, budgetID)
	if err != nil {
		return nil, fmt.Errorf("load transactions: %w", err)
	}
	defer rows.Close()

	var out []txnRow
	for rows.Next() {
		var r txnRow
		var importID *uuid.UUID
		var amount, direction, date, currency, accountNumber *string
		if err := rows.Scan(&r.ID, &r.BudgetID, &r.RawText, &r.PayeeID, &r.CategoryID, &r.Date, &r.CardAccount,
			&importID, &amount, &direction, &date, &currency, &accountNumber); err != nil {
			return nil, fmt.Errorf("scan transaction: %w", err)
		}
		if importID != nil {
			r.Statement = &statementRow{
				ImportID: *importID, Amount: deref(amount), Direction: deref(direction),
				Date: deref(date), Currency: deref(currency), AccountNumber: deref(accountNumber),
			}
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("load transactions: %w", err)
	}
	return out, nil
}

// fillFromStatement adds what the statement's other columns state, for fields
// the narration itself didn't give.
func fillFromStatement(p *narration.Parsed, st statementRow) {
	if p.Amount == "" {
		p.Amount = st.Amount
	}
	if p.Currency == "" {
		p.Currency = strings.ToUpper(st.Currency)
	}
	if p.Direction == "" {
		switch strings.ToLower(st.Direction) {
		case "debit":
			p.Direction = narration.Debit
		case "credit":
			p.Direction = narration.Credit
		}
	}
	if p.OccurredOn == nil {
		if d, err := time.ParseInLocation(time.DateOnly, st.Date, narration.BankZone); err == nil {
			p.OccurredOn = &d
		}
	}
	if p.AccountHint == "" && len(st.AccountNumber) >= 4 {
		p.AccountHint = st.AccountNumber[len(st.AccountNumber)-4:]
	}
}

func insertSources(ctx context.Context, tx pgx.Tx, parsed []parsedTxn, rep *report) error {
	batch := &pgx.Batch{}
	for _, p := range parsed {
		var occurredOn any
		if p.OccurredOn != nil {
			occurredOn = p.OccurredOn.Format(time.DateOnly)
		}
		var importID *uuid.UUID
		if p.Statement != nil {
			importID = &p.Statement.ImportID
		}
		batch.Queue(insertSourceSQL,
			p.BudgetID, p.ID, p.Kind, p.RawText,
			null(p.Channel), null(p.Merchant), null(p.VPA), null(p.Ref), null(p.AccountHint), null(p.Direction),
			null(p.Amount), null(p.Currency), occurredOn, p.OccurredAt, importID,
		)
	}
	results := tx.SendBatch(ctx, batch)
	for _, p := range parsed {
		var inserted bool
		err := results.QueryRow().Scan(&inserted)
		switch {
		case errors.Is(err, pgx.ErrNoRows): // already current: nothing returned
			rep.SourcesExisting++
		case err != nil:
			results.Close()
			return fmt.Errorf("insert source for transaction %s: %w", p.ID, err)
		case inserted:
			rep.SourcesInserted++
		default:
			rep.SourcesReparsed++
		}
	}
	return results.Close()
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func null(s string) any {
	if s == "" {
		return nil
	}
	return s
}
