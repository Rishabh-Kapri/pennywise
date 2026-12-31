// Command backfill-memory teaches the agent's memory the payments people
// confirmed before it existed: who each merchant is and where it belongs. The
// answers come from the transactions themselves; cipher_predictions only says
// what had been suggested. No bank text is copied.
//
// It also queues remembering for receipts that were read and never remembered.
// The running cipher does those jobs, with the owner's embedding model.
//
//	DATABASE_URL=... go run ./cmd/backfill-memory [-budget <uuid>] [-apply]
//	DATABASE_URL=... go run ./cmd/backfill-memory -replay [-months 6]
//
// Without -apply it changes nothing: the database is opened read-only. Running
// it again adds nothing. -replay works before the memory tables exist: it files
// old payments again, knowing only the ones before each, to see how often
// memory would have been right. Both print counts, never names or amounts.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/url"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/config"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/memory"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/factory"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// demoProviderID is the shared demo login (demoGoogleID in the API).
const demoProviderID = "pennywise-demo-user"

func main() {
	only := flag.String("budget", "", "only this budget (default: every one but the demo's)")
	apply := flag.Bool("apply", false, "save what is learned")
	again := flag.Bool("replay", false, "measure instead")
	months := flag.Int("months", 6, "with -replay, score payments this recent")
	flag.Parse()
	if err := run(*only, *apply && !*again, *again, *months); err != nil {
		logger.Fatal(err.Error())
	}
}

func run(only string, apply, again bool, months int) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	address := config.Load().DatabaseURL
	if !apply {
		u, err := url.Parse(address)
		if err != nil {
			return fmt.Errorf("DATABASE_URL isn't a valid address")
		}
		q := u.Query()
		q.Set("default_transaction_read_only", "on")
		u.RawQuery = q.Encode()
		address = u.String()
	}
	db, err := factory.ConnectDB(ctx, factory.Config{URL: address})
	if err != nil {
		return err
	}
	defer db.Close()
	rows, err := db.Pool.Query(ctx, `SELECT id FROM budgets b WHERE NOT deleted AND CASE WHEN $1<>'' THEN id::text=$1 ELSE NOT EXISTS (
 SELECT 1 FROM auth_providers p WHERE p.auth_user_id=b.user_id AND p.provider_id=$2) END ORDER BY created_at`, only, demoProviderID)
	if err != nil {
		return err
	}
	var budgets []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return err
		}
		budgets = append(budgets, id)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	var broker job.Broker // nil: only count
	if apply {
		jobs, err := factory.ConnectJob(ctx, factory.JobConfig{Driver: factory.JobDriverPostgres, BrokerURL: address, StoreURL: address})
		if err != nil {
			return err
		}
		defer jobs.Close()
		broker = jobs.Broker
	}
	merchants := memory.Merchants{Service: memory.Service{Store: db.Memory, Txn: db.DBTxn}}
	for i, id := range budgets {
		if again {
			payments, err := db.Memory.Payments(ctx, id, nil, false)
			if err != nil {
				return err
			}
			if len(payments) > 0 {
				fmt.Printf("Budget %d\n", i+1)
				report(replay(payments, time.Now().AddDate(0, -months, 0)))
			}
			continue
		}
		got, err := merchants.Backfill(ctx, id, !apply)
		if err != nil {
			return err
		}
		fmt.Printf("Budget %d: %d payments at %d merchants\n", i+1, got.Payments, got.Merchants)
		fmt.Printf("  answers: %d accepted, %d corrected, %d entered; %d were one-offs\n", got.Accepted, got.Corrected, got.Stated, got.Once)
		receipts, err := backfillReceipts(ctx, db.Pool, broker, id)
		if err != nil {
			return err
		}
		fmt.Printf("  receipts: %d never remembered\n", receipts)
		fmt.Printf("  merchants: %d settled, %d open, %d depend, %d without an answer\n", got.Settled, got.Open, got.Depends, got.Unanswered)
	}
	if !apply && !again {
		fmt.Println("Nothing was saved. Add -apply to save it.")
	}
	return nil
}

// backfillReceipts queues receipt.remember for each reading memory has nothing
// of, and returns how many there are. The job leaves out payments that are gone.
func backfillReceipts(ctx context.Context, pool *pgxpool.Pool, broker job.Broker, budget uuid.UUID) (int, error) {
	rows, err := pool.Query(ctx, `SELECT r.transaction_id FROM receipt_reads r JOIN transactions t ON t.id=r.transaction_id
 WHERE r.budget_id=$1 AND r.receipt IS NOT NULL AND NOT t.deleted AND t.status<>'REJECTED'
  AND NOT EXISTS (SELECT 1 FROM memory_episodes e WHERE e.budget_id=r.budget_id AND e.key='receipt:'||r.transaction_id::text)
 ORDER BY r.requested_at`, budget)
	if err != nil {
		return 0, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil || broker == nil {
		return len(ids), err
	}
	for _, id := range ids {
		payload, err := json.Marshal(model.ReceiptRememberPayload{TransactionID: id})
		if err != nil {
			return 0, err
		}
		if _, err := broker.Enqueue(ctx, model.JobTypeReceiptRemember, payload, job.WithQueue(model.QueueCipher), job.WithBudgetID(&budget)); err != nil {
			return 0, err
		}
	}
	return len(ids), nil
}
