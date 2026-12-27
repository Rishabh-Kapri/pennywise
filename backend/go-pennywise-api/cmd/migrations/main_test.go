package main

import (
	"context"
	"database/sql"
	"os"
	"testing"

	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
)

func TestDuplicateAssignmentsPreflight(t *testing.T) {
	url := os.Getenv("PENNYWISE_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("PENNYWISE_TEST_DATABASE_URL not set")
	}
	db, err := sql.Open("pgx", url)
	require.NoError(t, err)
	defer db.Close()
	db.SetMaxOpenConns(1) // Keep all temporary tables on the same connection.
	require.NoError(t, goose.SetDialect("postgres"))
	exec := func(query string) {
		t.Helper()
		_, err := db.Exec(query)
		require.NoError(t, err)
	}
	exec(`CREATE TEMP TABLE goose_db_version (id int, version_id bigint, is_applied boolean);
		INSERT INTO goose_db_version VALUES (1, 39, true);
		CREATE TEMP TABLE monthly_budgets (budget_id int, category_id int, month text);
		INSERT INTO monthly_budgets VALUES (1,2,'2026-01'), (2,2,'2026-01'), (1,2,'2026-02')`)
	ctx := context.Background()
	require.NoError(t, checkMonthlyAssignments(ctx, db, "up", nil))
	exec("INSERT INTO monthly_budgets VALUES (1,2,'2026-01')")
	for cmd, args := range map[string][]string{"up": nil, "up-by-one": nil, "up-to": {"40"}} {
		require.ErrorContains(t, checkMonthlyAssignments(ctx, db, cmd, args), "1 duplicate", cmd)
	}
	var count int
	require.NoError(t, db.QueryRow("SELECT count(*) FROM monthly_budgets").Scan(&count))
	require.Equal(t, 4, count, "the check changes no row")
}
