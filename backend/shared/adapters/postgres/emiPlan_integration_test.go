package postgres

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestEMIPlans(t *testing.T) {
	ctx := context.Background()
	m := newMoneyBudget(t)
	b, card, phone := m.budgetID, uuid.New(), uuid.New()
	_, err := m.pool.Exec(ctx, `INSERT INTO accounts(id,budget_id,name,type) VALUES($1,$2,'Card','creditCard')`, card, b)
	require.NoError(t, err)
	_, err = m.pool.Exec(ctx, `INSERT INTO categories(id,budget_id,name,category_group_id) SELECT $1,$2,'Phone',category_group_id FROM categories WHERE budget_id=$2 AND category_group_id IS NOT NULL LIMIT 1`, phone, b)
	require.NoError(t, err)
	add := func(account uuid.UUID, date string, amount float64, category *uuid.UUID) uuid.UUID {
		id := uuid.New()
		_, err := m.pool.Exec(ctx, `INSERT INTO transactions(id,budget_id,account_id,date,amount,status,category_id) VALUES($1,$2,$3,$4,$5,'APPROVED',$6)`, id, b, account, date, amount, category)
		require.NoError(t, err)
		return id
	}
	repo := NewEMIPlanRepository(m.pool)
	do := func(fn func(context.Context, model.AuditOperation) error) error {
		op := model.AuditOperation{ID: uuid.New(), BudgetID: b, Kind: "TEST"}
		return NewAudit(m.pool).Do(ctx, op, func(ctx context.Context) error { return fn(ctx, op) })
	}
	save := func(purchase uuid.UUID) error {
		return do(func(ctx context.Context, op model.AuditOperation) error {
			return repo.SaveEMIPlan(ctx, op, model.EMIPlanInput{PurchaseID: purchase, Months: 6, Instalment: 2100, FirstDate: "2026-02-10"})
		})
	}
	purchase := add(card, "2026-01-05", -12000, &phone)
	plan := func() model.EMIPlan {
		t.Helper()
		require.NoError(t, repo.MatchInstalments(ctx, b))
		plans, err := repo.EMIPlans(ctx, b, &purchase, "2026-04-01")
		require.NoError(t, err)
		require.Len(t, plans, 1)
		return plans[0]
	}
	require.ErrorIs(t, save(add(m.checking, "2026-01-05", -12000, nil)), repository.ErrNotFound, "only a card purchase converts")
	require.NoError(t, save(purchase))

	// Budgeted upfront: progress follows the dates.
	got := plan()
	require.Equal(t, "upfront", got.Status)
	require.Equal(t, 12600., got.Total)
	require.Equal(t, 4200., got.Paid)

	// Instalments posting with no credit means the purchase may count twice.
	first := add(card, "2026-02-11", -2100, &phone)
	add(card, "2026-02-12", -2100, nil) // the same month already has one
	second := add(card, "2026-03-10", -2100.4, &phone)
	got = plan()
	require.Equal(t, "credit_missing", got.Status)
	require.Len(t, got.Instalments, 2)
	require.Equal(t, first, got.Instalments[0].ID)
	require.Equal(t, second, got.Instalments[1].ID)
	require.Empty(t, got.CreditCandidates)

	credit := add(card, "2026-01-09", 12000, nil)
	got = plan()
	require.Len(t, got.CreditCandidates, 1)
	require.Nil(t, got.Credit, "it could be a refund, so a person confirms")
	require.NoError(t, do(func(ctx context.Context, op model.AuditOperation) error {
		return repo.SetCredit(ctx, op, got.ID, &credit, true)
	}))
	got = plan()
	require.Equal(t, "converted", got.Status)
	require.Equal(t, credit, got.Credit.ID)
	require.Equal(t, 4200.4, got.Paid)
	var spent float64
	require.NoError(t, m.pool.QueryRow(ctx, `SELECT sum(amount) FROM transactions WHERE category_id=$1`, phone).Scan(&spent))
	require.InDelta(t, -4200.4, spent, 0.001, "purchase and credit cancel; the instalments are the spending")
	posted, err := repo.PostedEMIs(ctx, b, card)
	require.NoError(t, err)
	require.Equal(t, []model.PostedEMI{{Purchase: 12000, Instalment: 2100}}, posted)

	// An instalment someone removed isn't matched again, and can be put back.
	set := func(linked bool) {
		require.NoError(t, do(func(ctx context.Context, op model.AuditOperation) error {
			return repo.SetInstalment(ctx, op, got.ID, second, linked)
		}))
	}
	set(false)
	require.Len(t, plan().Instalments, 1)
	set(true)
	require.Len(t, plan().Instalments, 2)

	require.NoError(t, do(func(ctx context.Context, op model.AuditOperation) error { return repo.DeleteEMIPlan(ctx, op, got.ID) }))
	var left int
	require.NoError(t, m.pool.QueryRow(ctx, `SELECT count(*) FROM transactions WHERE account_id=$1 AND NOT deleted`, card).Scan(&left))
	require.Equal(t, 5, left, "removing the plan keeps every entry")
}
