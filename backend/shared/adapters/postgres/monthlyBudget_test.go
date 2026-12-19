package postgres

import (
	"context"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMonthlyBudgetSetBudgetedCreatesThenUpdates(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	s := newSeed(t, pool)
	repo := NewMonthlyBudgetRepository(pool)

	require.NoError(t, repo.SetBudgeted(ctx, s.budgetID, s.categoryID, "2025-06", 2500))
	require.NoError(t, repo.SetBudgeted(ctx, s.budgetID, s.categoryID, "2025-06", 1800))

	var n int
	var budgeted float64
	require.NoError(t, pool.QueryRow(ctx, `
		SELECT COUNT(*), MAX(budgeted)::float8 FROM monthly_budgets
		WHERE budget_id = $1 AND category_id = $2 AND month = '2025-06'`,
		s.budgetID, s.categoryID).Scan(&n, &budgeted))
	require.Equal(t, 1, n)
	require.Equal(t, 1800.0, budgeted)
}

// Two first writes for one month used to both insert (C4).
func TestMonthlyBudgetSetBudgetedConcurrentFirstWritesShareARow(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	s := newSeed(t, pool)
	repo := NewMonthlyBudgetRepository(pool)

	var wg sync.WaitGroup
	errs := make([]error, 8)
	for i := range errs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			errs[i] = repo.SetBudgeted(ctx, s.budgetID, s.category2, "2025-07", 100)
		}(i)
	}
	wg.Wait()
	for _, err := range errs {
		require.NoError(t, err)
	}
	var n int
	require.NoError(t, pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM monthly_budgets WHERE budget_id = $1 AND category_id = $2 AND month = '2025-07'`,
		s.budgetID, s.category2).Scan(&n))
	require.Equal(t, 1, n)
}

func TestMonthlyBudgetRefusesMalformedMonth(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	s := newSeed(t, pool)
	require.Error(t, NewMonthlyBudgetRepository(pool).SetBudgeted(ctx, s.budgetID, s.categoryID, "2025-13", 1))
	require.Error(t, NewMonthlyBudgetRepository(pool).SetBudgeted(ctx, s.budgetID, s.categoryID, "2025-06-01", 1))
}
