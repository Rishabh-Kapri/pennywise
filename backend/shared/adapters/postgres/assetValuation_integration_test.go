package postgres

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestAssetValuations(t *testing.T) {
	ctx := context.Background()
	m := newMoneyBudget(t)
	b, fund := m.budgetID, uuid.New()
	addAccount(t, m.pool, b, fund, "Fund", "asset")
	move := func(date string, amount float64) {
		mustExec(t, m.pool, `INSERT INTO transactions(id,budget_id,account_id,date,amount,status) VALUES(gen_random_uuid(),$1,$2,$3,$4,'APPROVED')`, b, fund, date, amount)
	}
	repo := NewAssetValuationRepository(m.pool)
	save := func(account uuid.UUID, asOf string, value *float64) error {
		op := model.AuditOperation{ID: uuid.New(), BudgetID: b, Kind: "TEST"}
		return NewAudit(m.pool).Do(ctx, op, func(ctx context.Context) error { return repo.SaveValuation(ctx, op, account, asOf, value) })
	}
	at := func(v float64) *float64 { return &v }
	worth := func() []float64 {
		t.Helper()
		points, err := NewReportRepository(m.pool).GetNetWorthByMonth(ctx, model.ReportParams{
			BudgetID: b, Start: "2026-02-01", End: "2026-06-01", AccountIDs: []uuid.UUID{fund},
		})
		require.NoError(t, err)
		values := []float64{}
		for _, p := range points {
			require.Equal(t, p.Assets, p.Investments)
			values = append(values, p.Assets)
		}
		return values
	}
	move("2026-01-10", 1000)
	move("2026-04-10", 500)
	require.Equal(t, []float64{1000, 1000, 1500, 1500}, worth())
	require.NoError(t, save(fund, "2026-01-31", at(1100)))
	require.NoError(t, save(fund, "2026-03-31", at(1300)))
	require.NoError(t, save(fund, "2026-05-31", at(1700)))
	// Money moved in after a valuation adds to it until the next one.
	require.Equal(t, []float64{1100, 1300, 1800, 1700}, worth())
	list, err := repo.Valuations(ctx, b, fund)
	require.NoError(t, err)
	require.Equal(t, []model.AssetValuation{
		{AsOf: "2026-05-31", Value: 1700, MoneyIn: 1500, Change: -100},
		{AsOf: "2026-03-31", Value: 1300, MoneyIn: 1000, Change: 200},
		{AsOf: "2026-01-31", Value: 1100, MoneyIn: 1000, Change: 100},
	}, list)
	accounts := NewAccountRepository(m.pool)
	find := func() model.Account {
		all, err := accounts.GetAll(ctx, b)
		require.NoError(t, err)
		for _, a := range all {
			if a.ID == fund {
				return a
			}
			require.Nil(t, a.Value)
		}
		t.Fatal("no fund")
		return model.Account{}
	}
	require.Equal(t, 1500., find().Balance)
	require.Equal(t, 1700., *find().Value)

	// On a day, what was moved and revalued by then. A later entry isn't in it.
	move("2027-01-10", 9000)
	for day, want := range map[string]float64{"2026-01-09": 0, "2026-01-30": 1000, "2026-01-31": 1100, "2026-04-10": 1800, "2026-06-01": 1700, "2027-01-10": 10700} {
		held, err := accounts.HeldOn(ctx, b, day)
		require.NoError(t, err)
		require.Equal(t, want, held[fund], day)
	}
	require.Equal(t, 10700., *find().Value)
	mustExec(t, m.pool, `DELETE FROM transactions WHERE date='2027-01-10' AND budget_id=$1`, b)

	// Selling at a gain leaves the ledger below zero, but the asset is empty.
	move("2026-06-05", -1700)
	_, err = accounts.Update(ctx, b, fund, model.Account{Name: "Fund", Closed: true})
	require.NoError(t, err)
	require.Zero(t, *find().Value)

	require.ErrorIs(t, save(m.checking, "2026-01-31", at(5)), repository.ErrNotFound)
	before := worth()
	require.ErrorIs(t, save(fund, "2026-05-31", nil), repository.ErrAssetClosed)
	require.ErrorIs(t, save(fund, "2026-05-31", at(1800)), repository.ErrAssetClosed)
	require.ErrorIs(t, save(fund, "2026-06-06", at(50)), repository.ErrAssetClosed)
	unchanged, err := repo.Valuations(ctx, b, fund)
	require.NoError(t, err)
	require.Equal(t, list, unchanged)
	require.Equal(t, before, worth())
	require.True(t, find().Closed)
	require.Zero(t, *find().Value)

	_, err = accounts.Update(ctx, b, fund, model.Account{Name: "Fund"})
	require.NoError(t, err)
	require.NoError(t, save(fund, "2026-05-31", nil))
	require.ErrorIs(t, save(fund, "2026-05-31", nil), repository.ErrNotFound)
	var flows int
	require.NoError(t, m.pool.QueryRow(ctx, `SELECT count(*) FROM category_flows WHERE budget_id=$1`, b).Scan(&flows))
	require.Zero(t, flows, "a valuation never reaches the budget")
}
