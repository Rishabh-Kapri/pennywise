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
	mustExec(t, m.pool, `INSERT INTO categories(id,budget_id,name,category_group_id) SELECT x.id,$1,x.name,category_group_id FROM categories,(VALUES($2::uuid,'Food'),($3::uuid,'Fuel')) x(id,name)
 WHERE budget_id=$1 AND category_group_id IS NOT NULL AND categories.id=(SELECT id FROM categories WHERE budget_id=$1 AND category_group_id IS NOT NULL ORDER BY id LIMIT 1)`, b, food, fuel)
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
	mustExec(t, m.pool, `INSERT INTO transactions(id,budget_id,account_id,date,amount,status,category_id) VALUES($1,$2,$3,'2026-01-20',-1500,'APPROVED',$4)`, uuid.New(), b, m.checking, food)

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

// The detail must list exactly what the summary added up, whatever keeps an
// entry in or out of the budget.
func TestMonthDetailAddsUpToSpent(t *testing.T) {
	type entry struct {
		account  uuid.UUID
		date     string
		amount   float64
		status   string
		deleted  bool
		category *uuid.UUID
		parts    string
		peer     int // the entry it's linked to, from 1
	}
	for name, tt := range map[string]struct {
		setup   string // run with the budget ID
		entries func(m *moneyBudget, food, fuel *uuid.UUID) []entry
		want    []float64 // the amounts listed, newest first
	}{
		"before the budget start": {
			setup: `UPDATE accounts SET budget_start_date='2026-01-15',budget_opening_balance=1000 WHERE budget_id=$1 AND type='checking'`,
			entries: func(m *moneyBudget, food, _ *uuid.UUID) []entry {
				return []entry{{account: m.checking, date: "2026-01-05", amount: -800, category: food}, {account: m.checking, date: "2026-01-15", amount: -200, category: food}}
			},
			want: []float64{-200},
		},
		"split payment": {
			entries: func(m *moneyBudget, food, fuel *uuid.UUID) []entry {
				return []entry{{account: m.checking, date: "2026-01-10", amount: -1000, category: fuel,
					parts: `[{"categoryId":"` + food.String() + `","amount":-300.25},{"categoryId":"` + fuel.String() + `","amount":-699.75}]`}}
			},
			want: []float64{-300.25},
		},
		"rejected and deleted": {
			entries: func(m *moneyBudget, food, _ *uuid.UUID) []entry {
				return []entry{{account: m.checking, date: "2026-01-10", amount: -400, category: food, status: "REJECTED"},
					{account: m.checking, date: "2026-01-11", amount: -500, category: food, deleted: true},
					{account: m.checking, date: "2026-01-12", amount: -60, category: food, status: "UNAPPROVED"}}
			},
			want: []float64{-60},
		},
		"tracking account": {
			entries: func(m *moneyBudget, food, _ *uuid.UUID) []entry {
				return []entry{{account: m.loan, date: "2026-01-10", amount: -400, category: food}, {account: m.checking, date: "2026-01-11", amount: -70, category: food}}
			},
			want: []float64{-70},
		},
		"deleted account": {
			setup: `UPDATE accounts SET deleted=true WHERE budget_id=$1 AND type='savings'`,
			entries: func(m *moneyBudget, food, _ *uuid.UUID) []entry {
				return []entry{{account: m.savings, date: "2026-01-10", amount: -400, category: food}, {account: m.checking, date: "2026-01-11", amount: -70, category: food}}
			},
			want: []float64{-70},
		},
		// The other side is before its account's start, so only this side moved
		// budget money and it still counts in the category it had.
		"linked transfer that still counts": {
			setup: `UPDATE accounts SET budget_start_date='2026-01-15',budget_opening_balance=1000 WHERE budget_id=$1 AND type='savings'`,
			entries: func(m *moneyBudget, food, _ *uuid.UUID) []entry {
				return []entry{{account: m.checking, date: "2026-01-07", amount: -758.35, category: food, peer: 2}, {account: m.savings, date: "2026-01-08", amount: 758.35, peer: 1}}
			},
			want: []float64{-758.35},
		},
		"linked transfer between budget accounts": {
			entries: func(m *moneyBudget, food, _ *uuid.UUID) []entry {
				return []entry{{account: m.checking, date: "2026-01-07", amount: -758.35, category: food, peer: 2}, {account: m.savings, date: "2026-01-08", amount: 758.35, peer: 1},
					{account: m.checking, date: "2026-01-09", amount: -90, category: food}}
			},
			want: []float64{-90},
		},
		"refund and identical purchases": {
			entries: func(m *moneyBudget, food, fuel *uuid.UUID) []entry {
				return []entry{{account: m.checking, date: "2026-01-12", amount: 550, category: food}, {account: m.checking, date: "2026-01-11", amount: -100, category: food},
					{account: m.checking, date: "2026-01-11", amount: -100, category: food}, {account: m.checking, date: "2026-01-11", amount: -100, category: fuel}}
			},
			want: []float64{550, -100, -100},
		},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			m := newMoneyBudget(t)
			food, fuel := m.categories[0], m.categories[1]
			if tt.setup != "" {
				mustExec(t, m.pool, tt.setup, m.budgetID)
			}
			entries := tt.entries(m, &food, &fuel)
			ids := make([]uuid.UUID, len(entries))
			for i, e := range entries {
				ids[i] = uuid.New()
				if e.status == "" {
					e.status = "APPROVED"
				}
				mustExec(t, m.pool, `INSERT INTO transactions(id,budget_id,account_id,date,amount,status,deleted,category_id,category_parts) VALUES($1,$2,$3,$4,$5,$6,$7,$8,nullif($9,'')::jsonb)`,
					ids[i], m.budgetID, e.account, e.date, e.amount, e.status, e.deleted, e.category, e.parts)
			}
			for i, e := range entries {
				if e.peer > 0 { // as ResolveTransfer links them
					mustExec(t, m.pool, `UPDATE transactions SET transfer_transaction_id=$2,transfer_account_id=$3,prior_budget_category_id=category_id,category_id=NULL WHERE id=$1`,
						ids[i], ids[e.peer-1], entries[e.peer-1].account)
				}
			}
			repo := NewMonthReviewRepository(m.pool)
			review, err := repo.MonthReview(ctx, m.budgetID, "2026-01")
			require.NoError(t, err)
			checked := 0
			for _, line := range review.Lines {
				detail, err := repo.MonthDetail(ctx, m.budgetID, line.ID, "2026-01")
				require.NoError(t, err)
				var listed []float64
				sum := 0.
				for _, x := range detail.Transactions {
					listed = append(listed, x.Amount)
					sum += x.Amount
					require.Equal(t, line.Name, x.CategoryName)
				}
				if line.ID == food {
					checked++
					require.Equal(t, tt.want, listed)
				}
				require.InDelta(t, line.Spent, -sum, 0.001, "the detail of %s adds up to its spent", line.Name)
			}
			require.Equal(t, 1, checked, "the category is in the review")
		})
	}
}
