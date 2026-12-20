package main

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"

	"github.com/pressly/goose/v3"
)

func TestDuplicateAssignmentsPreflight(t *testing.T) {
	url := os.Getenv("PENNYWISE_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("PENNYWISE_TEST_DATABASE_URL not set")
	}
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1) // Keep all temporary tables on the same connection.
	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatal(err)
	}
	exec := func(query string) {
		t.Helper()
		if _, err := db.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	exec("CREATE TEMP TABLE goose_db_version (id int, version_id bigint, is_applied boolean)")
	exec("INSERT INTO goose_db_version VALUES (1, 39, true)")
	exec("CREATE TEMP TABLE monthly_budgets (budget_id int, category_id int, month text)")
	exec("INSERT INTO monthly_budgets VALUES (1,2,'2026-01'), (2,2,'2026-01'), (1,2,'2026-02')")
	ctx := context.Background()
	if err := checkMonthlyAssignments(ctx, db, "up", nil); err != nil {
		t.Fatal(err)
	}
	exec("INSERT INTO monthly_budgets VALUES (1,2,'2026-01')")
	for _, cmd := range []string{"up", "up-by-one", "up-to"} {
		var args []string
		if cmd == "up-to" {
			args = []string{"40"}
		}
		if err := checkMonthlyAssignments(ctx, db, cmd, args); err == nil || !strings.Contains(err.Error(), "1 duplicate") {
			t.Fatalf("%s should block duplicate rows: %v", cmd, err)
		}
	}
	var count int
	if err := db.QueryRow("SELECT count(*) FROM monthly_budgets").Scan(&count); err != nil || count != 4 {
		t.Fatalf("expected all four rows preserved, got %d (%v)", count, err)
	}
}
