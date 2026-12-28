// Command backfill-sources moves the bank text stored on transactions
// (raw_bank_text) into transaction_sources and learns counterparty_aliases
// from it.
//
// Everything runs in one database transaction: either every source and alias
// is written or nothing is. Re-running is safe: every existing source is
// parsed again from its text and updated only if the parsed fields changed,
// so a parser fix reaches existing rows by running this again. Existing
// aliases (budget_id, channel, merchant) are left as they are.
//
// Parsing is local and rule-based (shared/utils/narration); no text leaves the
// process. Alias embeddings are not computed here. Only statement lines can be
// parsed: alert emails are skipped, and their existing sources are left as they
// are, because the rules that read them are gone.
//
//	go run ./cmd/backfill-sources [-budget <uuid>] [-dry-run]
package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/config"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/factory"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils/narration"
)

// advisoryLockKey keeps two runs from interleaving.
const advisoryLockKey = "backfill-sources"

func main() {
	budgetFlag := flag.String("budget", "", "backfill only this budget (default: every budget)")
	dryRun := flag.Bool("dry-run", false, "do all the work, print the report, then roll back")
	flag.Parse()

	ctx := context.Background()
	log := logger.Logger(ctx)

	var budgetID *uuid.UUID
	if *budgetFlag != "" {
		id, err := uuid.Parse(*budgetFlag)
		if err != nil {
			logger.Fatal("invalid -budget: %v", err)
		}
		budgetID = &id
	}

	cfg := config.Load()
	db, err := factory.ConnectDB(ctx, factory.Config{Driver: cfg.DatabaseDriver, URL: cfg.DatabaseURL})
	if err != nil {
		logger.Fatal(err.Error())
	}
	defer db.Close()
	if db.Pool == nil {
		logger.Fatal("backfill-sources needs the postgres driver")
	}

	report, err := run(ctx, db.Pool, budgetID, *dryRun)
	if err != nil {
		log.Error("backfill failed, nothing was written", "error", err)
		db.Close()
		os.Exit(1)
	}
	report.print()
}

func run(ctx context.Context, pool *pgxpool.Pool, budgetID *uuid.UUID, dryRun bool) (*report, error) {
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return nil, fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback(ctx) // no-op after Commit

	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, advisoryLockKey); err != nil {
		return nil, fmt.Errorf("lock: %w", err)
	}

	rows, err := loadTransactions(ctx, tx, budgetID)
	if err != nil {
		return nil, err
	}

	rep := newReport(dryRun)
	rep.Transactions = len(rows)

	parsed := make([]parsedTxn, 0, len(rows))
	for _, r := range rows {
		p := narration.ParseWith(r.RawText, narration.Hint{CardAccount: r.CardAccount})
		if p.Kind == narration.KindEmail {
			rep.EmailsSkipped++
			continue
		}
		if p.Kind == narration.KindStatementLine && r.Statement != nil {
			fillFromStatement(&p, *r.Statement)
			rep.StatementMatched++
		}
		parsed = append(parsed, parsedTxn{txnRow: r, Parsed: p})
		rep.countParsed(r, p)
	}

	if err := insertSources(ctx, tx, parsed, rep); err != nil {
		return nil, err
	}

	aliases, conflicts := learnAliases(parsed)
	rep.Conflicts = conflicts
	if rep.PayeeNames, err = payeeNames(ctx, tx, conflicts); err != nil {
		return nil, err
	}
	if err := insertAliases(ctx, tx, aliases, rep); err != nil {
		return nil, err
	}

	if dryRun {
		return rep, nil // deferred Rollback discards everything
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit: %w", err)
	}
	return rep, nil
}

const insertSourceSQL = `
	INSERT INTO transaction_sources (
		budget_id, transaction_id, kind, raw_text,
		channel, merchant, vpa, ref, account_hint, direction,
		amount, currency, occurred_on, occurred_at, statement_import_id
	) VALUES (
		$1, $2, $3, $4,
		$5, $6, $7, $8, $9, $10,
		$11::text::numeric, $12, $13::date, $14, $15
	)
	-- An existing row is re-parsed: its parsed fields are replaced, but only
	-- when they changed. raw_text and rewards are kept, and a statement link
	-- is only ever added, never cleared.
	ON CONFLICT (transaction_id, kind) DO UPDATE SET
		channel = EXCLUDED.channel,
		merchant = EXCLUDED.merchant,
		vpa = EXCLUDED.vpa,
		ref = EXCLUDED.ref,
		account_hint = EXCLUDED.account_hint,
		direction = EXCLUDED.direction,
		amount = EXCLUDED.amount,
		currency = EXCLUDED.currency,
		occurred_on = EXCLUDED.occurred_on,
		occurred_at = EXCLUDED.occurred_at,
		statement_import_id = COALESCE(EXCLUDED.statement_import_id, transaction_sources.statement_import_id),
		updated_at = now()
	WHERE (transaction_sources.channel, transaction_sources.merchant, transaction_sources.vpa,
	       transaction_sources.ref, transaction_sources.account_hint, transaction_sources.direction,
	       transaction_sources.amount, transaction_sources.currency, transaction_sources.occurred_on,
	       transaction_sources.occurred_at, transaction_sources.statement_import_id)
	      IS DISTINCT FROM
	      (EXCLUDED.channel, EXCLUDED.merchant, EXCLUDED.vpa,
	       EXCLUDED.ref, EXCLUDED.account_hint, EXCLUDED.direction,
	       EXCLUDED.amount, EXCLUDED.currency, EXCLUDED.occurred_on,
	       EXCLUDED.occurred_at,
	       COALESCE(EXCLUDED.statement_import_id, transaction_sources.statement_import_id))
	RETURNING (xmax = 0) AS inserted`

const insertAliasSQL = `
	INSERT INTO counterparty_aliases (
		budget_id, channel, merchant, payee_id, category_id, source, hit_count, last_seen_at
	) VALUES ($1, $2, $3, $4, $5, 'AUTO_LEARNED', $6, $7)
	ON CONFLICT (budget_id, channel, merchant) DO NOTHING`
