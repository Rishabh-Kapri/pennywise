package postgres

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

// Exercise the actual upgrade on a separate database. The shared test pool
// already has the latest schema and must never be downgraded.
func TestMoney_BalanceMigration(t *testing.T) {
	url := os.Getenv(testDatabaseURLEnv)
	if url == "" {
		t.Skipf("%s not set", testDatabaseURLEnv)
	}
	const first = "00040"
	pool, drop, err := createMigratedDatabase(url, first)
	require.NoError(t, err)
	t.Cleanup(drop)
	ctx := context.Background()
	m := seedMoneyBudget(t, pool)
	exec := func(query string, args ...any) {
		t.Helper()
		_, err := pool.Exec(ctx, query, args...)
		require.NoError(t, err)
	}
	exec(`UPDATE accounts SET type='creditCard' WHERE id=$1`, m.savings)
	exec(`INSERT INTO transactions (budget_id,account_id,category_id,date,amount,status,deleted) VALUES
        ($1,$2,$5,'2025-12-01',5000,'MANUAL',false),
        ($1,$3,$6,'2025-12-31',-1200.25,'APPROVED',false),
        ($1,$2,NULL,'2026-01-02',-300,'MANUAL',false),
        ($1,$3,NULL,'2026-01-02',300,'MANUAL',false),
        ($1,$3,$6,'2026-01-09',50.25,'APPROVED',false),
        ($1,$2,$7,'2026-01-10',-100,'MANUAL',false),
        ($1,$2,$7,'2026-01-12',-90,'REJECTED',false),
        ($1,$2,$7,'2026-01-13',-20,'MANUAL',true),
        ($1,$4,$7,'2026-01-14',800,'MANUAL',false),
        ($1,$2,NULL,'2026-03-01',-75,'MANUAL',false)`,
		m.budgetID, m.checking, m.savings, m.loan, m.inflowID, m.categories[0], m.categories[1])
	// The second category's January carryover deliberately missed the 100 purchase.
	exec(`INSERT INTO monthly_budgets (budget_id,category_id,month,budgeted,carryover_balance) VALUES
        ($1,$2,'2025-12',1000,-200.25), ($1,$3,'2025-12',500,500),
        ($1,$4,'2025-12',0,3500), ($1,$2,'2026-01',200,50),
        ($1,$3,'2026-01',0,500), ($1,$4,'2026-01',0,3300)`,
		m.budgetID, m.categories[0], m.categories[1], m.inflowID)
	// Compare in minor units, including months with no writes.
	snapshot := func() map[string][]int64 {
		t.Helper()
		rows, err := pool.Query(ctx, `SELECT month,
            (sum(available_balance) FILTER (WHERE category_id=$2)*100)::bigint,
            (sum(available_balance) FILTER (WHERE category_id=$3)*100)::bigint,
            (sum(available_balance) FILTER (WHERE category_id=$4)*100)::bigint
            FROM category_balances_by_month WHERE budget_id=$1 AND month BETWEEN '2025-12' AND '2026-03'
            GROUP BY month`, m.budgetID, m.categories[0], m.categories[1], m.inflowID)
		require.NoError(t, err)
		defer rows.Close()
		result := map[string][]int64{}
		for rows.Next() {
			var month string
			var a, b, rta int64
			require.NoError(t, rows.Scan(&month, &a, &b, &rta))
			result[month] = []int64{a, b, rta}
		}
		require.NoError(t, rows.Err())
		return result
	}
	want := map[string][]int64{"2025-12": {-20025, 50000, 350000}, "2026-01": {5000, 50000, 330000}}
	require.Equal(t, want, snapshot())
	require.NoError(t, applyMigrations(ctx, pool, first, ""))
	want["2026-01"] = []int64{5000, 40000, 330000}
	want["2026-02"] = want["2026-01"]
	want["2026-03"] = []int64{5000, 40000, 322500}
	require.Equal(t, want, snapshot())
	m.checkIdentities(t, "after migration")
}
