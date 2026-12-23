package postgres

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestMonthReview(t *testing.T) {
	ctx := context.Background()
	m := newMoneyBudget(t)
	b, food, fuel := m.budgetID, uuid.New(), uuid.New()
	_, err := m.pool.Exec(ctx, `INSERT INTO categories(id,budget_id,name,category_group_id) SELECT x.id,$1,x.name,category_group_id FROM categories,(VALUES($2::uuid,'Food'),($3::uuid,'Fuel')) x(id,name)
 WHERE budget_id=$1 AND category_group_id IS NOT NULL AND categories.id=(SELECT id FROM categories WHERE budget_id=$1 AND category_group_id IS NOT NULL ORDER BY id LIMIT 1)`, b, food, fuel)
	require.NoError(t, err)
	repo, audit := NewMonthReviewRepository(m.pool), NewAudit(m.pool)
	assign := func(category uuid.UUID, delta int64) {
		t.Helper()
		op := model.AuditOperation{ID: uuid.New(), BudgetID: b, Kind: "SET_ASSIGNMENT", Increment: true}
		require.NoError(t, audit.Do(ctx, op, func(ctx context.Context) error {
			return NewAssignmentWriter(m.pool).Adjust(ctx, b, category, "2026-01", delta)
		}))
	}
	assign(food, 100000)
	assign(fuel, 50000)
	op := model.AuditOperation{ID: uuid.New(), BudgetID: b, Kind: "SAVE_PLAN"}
	require.NoError(t, audit.Do(ctx, op, func(ctx context.Context) error { return audit.SavePlan(ctx, op, "2026-01", 0, true) }))
	move := model.AuditOperation{ID: uuid.New(), BudgetID: b, Kind: "MOVE_MONEY", Increment: true}
	require.NoError(t, audit.Do(ctx, move, func(ctx context.Context) error {
		if err := NewAssignmentWriter(m.pool).Adjust(ctx, b, fuel, "2026-01", -20000); err != nil {
			return err
		}
		return NewAssignmentWriter(m.pool).Adjust(ctx, b, food, "2026-01", 20000)
	}))
	_, err = m.pool.Exec(ctx, `INSERT INTO transactions(id,budget_id,account_id,date,amount,status,category_id) VALUES($1,$2,$3,'2026-01-20',-1500,'APPROVED',$4)`, uuid.New(), b, m.checking, food)
	require.NoError(t, err)

	line := func(month string, id uuid.UUID) model.MonthLine {
		t.Helper()
		review, err := repo.MonthReview(ctx, b, month)
		require.NoError(t, err)
		for _, l := range review.Lines {
			if l.ID == id {
				return l
			}
		}
		t.Fatal("no line")
		return model.MonthLine{}
	}
	got := line("2026-01", food)
	require.Equal(t, []float64{0, 1000, 1200, 1500, -300}, []float64{got.Opening, got.Original, got.Final, got.Spent, got.Closing})
	require.Equal(t, map[uuid.UUID]int{fuel: 1}, got.Sources)
	require.Equal(t, 300., line("2026-01", fuel).Free)

	// The deficit carries into the same category, and only there.
	require.Equal(t, -300., line("2026-02", food).Opening)
	january, err := repo.MonthReview(ctx, b, "2026-01")
	require.NoError(t, err)
	var ready, total float64
	require.NoError(t, m.pool.QueryRow(ctx, `SELECT sum(available_balance) FILTER (WHERE is_system),sum(available_balance) FROM category_balances_by_month WHERE budget_id=$1 AND month=to_char(now(),'YYYY-MM')`, b).Scan(&ready, &total))
	require.Equal(t, ready, january.ReadyToAssign)
	require.Equal(t, -1500., ready, "only assignments leave Ready to Assign, not the overspending")

	detail, err := repo.MonthDetail(ctx, b, food, "2026-01")
	require.NoError(t, err)
	require.Len(t, detail.Transactions, 1)
	require.Len(t, detail.Changes, 2)
	require.Equal(t, "Fuel", detail.Changes[1].Other)
	require.Equal(t, 200., detail.Changes[1].Amount)

	n, err := repo.Overspent(ctx, b, "2026-01")
	require.NoError(t, err)
	require.Equal(t, 1, n)
	require.NoError(t, repo.MarkReviewed(ctx, b, nil, "2026-01"))
	n, err = repo.Overspent(ctx, b, "2026-01")
	require.NoError(t, err)
	require.Zero(t, n)
}
