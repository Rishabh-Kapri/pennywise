package postgres

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// Splitting a payment moves money between categories and nothing else.
func TestCategorySplit(t *testing.T) {
	ctx := context.Background()
	pool, repo, s := setup(t)
	a, reports := NewAudit(pool), NewReportRepository(pool)
	exec := func(sql string, args ...any) {
		t.Helper()
		_, err := pool.Exec(ctx, sql, args...)
		require.NoError(t, err)
	}
	inflow := uuid.New()
	exec(`INSERT INTO categories(id,name,budget_id,category_group_id,is_system) SELECT $1,'Inflow',budget_id,category_group_id,true FROM categories WHERE id=$2`, inflow, s.categoryID)
	exec(`UPDATE budgets SET metadata=jsonb_build_object('inflowCategoryId',$2::text) WHERE id=$1`, s.budgetID, inflow)
	income := newTxn(s, "2026-03-01", 50000)
	income.CategoryID = &inflow
	mustCreate(t, repo, income)
	mustCreate(t, repo, newTxn(s, "2026-03-04", -500))
	shop := mustCreate(t, repo, newTxn(s, "2026-03-10", -6000.30))

	type totals struct {
		Balance, Available, Ready, Spent, Expense, CashSpent, Income float64
		Payments                                                     int
		Outflow                                                      float64
	}
	measure := func() (out totals, spent map[uuid.UUID]float64) {
		t.Helper()
		require.NoError(t, pool.QueryRow(ctx, `SELECT (SELECT sum(amount) FROM account_ledger WHERE budget_id=$1),
 (SELECT sum(available_balance) FROM category_balances_by_month WHERE budget_id=$1 AND month='2026-03'),
 (SELECT available_balance FROM category_balances_by_month WHERE category_id=$2 AND month='2026-03')`, s.budgetID, inflow).
			Scan(&out.Balance, &out.Available, &out.Ready))
		spent = map[uuid.UUID]float64{}
		rows, err := reports.GetSpendingRows(ctx, s.budgetID, "2026-03-01", "2026-04-01", nil, nil, nil)
		require.NoError(t, err)
		for _, r := range rows {
			spent[r.CategoryID] = r.Net
			out.Spent += r.Net
		}
		months, err := reports.GetExpenseRows(ctx, s.budgetID, "2026-03-01", "2026-04-01", nil, nil, nil)
		require.NoError(t, err)
		for _, r := range months {
			require.InDelta(t, spent[r.CategoryID], r.Net, 0.001)
			out.Expense += r.Net
		}
		flows, err := reports.GetCashFlowSpendingRows(ctx, s.budgetID, "2026-03-01", "2026-04-01", nil, nil, nil)
		require.NoError(t, err)
		for _, r := range flows {
			out.CashSpent += r.Net
		}
		earned, err := reports.GetIncomeRows(ctx, s.budgetID, "2026-03-01", "2026-04-01", nil, nil)
		require.NoError(t, err)
		for _, r := range earned {
			out.Income += r.Amount
		}
		page, err := repo.GetAllNormalized(ctx, s.budgetID, nil)
		require.NoError(t, err)
		out.Payments, out.Outflow = page.Total, page.Totals.Outflow
		return out, spent
	}
	same := func(want, got totals) {
		t.Helper()
		for _, pair := range [][2]float64{{want.Balance, got.Balance}, {want.Available, got.Available}, {want.Ready, got.Ready}, {want.Spent, got.Spent},
			{want.Expense, got.Expense}, {want.CashSpent, got.CashSpent}, {want.Income, got.Income}, {want.Outflow, got.Outflow}} {
			require.InDelta(t, pair[0], pair[1], 0.001)
		}
		require.Equal(t, want.Payments, got.Payments)
	}
	before, spentBefore := measure()
	require.InDelta(t, -6500.30, spentBefore[s.categoryID], 0.001)

	op := model.AuditOperation{ID: uuid.New(), BudgetID: s.budgetID, Kind: "UPDATE_TRANSACTION"}
	split := newTxn(s, "2026-03-10", -6000.30)
	split.CategoryID = &s.category2
	split.CategoryParts = model.CategoryParts{{CategoryID: s.categoryID, Amount: -1800.10}, {CategoryID: s.category2, Amount: -4200.20}}
	require.NoError(t, a.Do(ctx, op, func(ctx context.Context) error { return repo.Update(ctx, s.budgetID, shop.ID, split) }))

	after, spent := measure()
	same(before, after)
	require.InDelta(t, -2300.10, spent[s.categoryID], 0.001)
	require.InDelta(t, -4200.20, spent[s.category2], 0.001)
	saved, err := repo.GetById(ctx, s.budgetID, shop.ID)
	require.NoError(t, err)
	require.Equal(t, split.CategoryParts, saved.CategoryParts)

	// Either category finds the payment, and counts only its own share.
	for category, want := range map[uuid.UUID]struct {
		n   int
		out float64
	}{s.categoryID: {2, 2300.10}, s.category2: {1, 4200.20}} {
		page, err := repo.GetAllNormalized(ctx, s.budgetID, &model.TransactionFilter{CategoryIDs: []uuid.UUID{category}})
		require.NoError(t, err)
		require.Len(t, page.Data, want.n)
		require.Equal(t, want.n, page.Total)
		require.InDelta(t, want.out, page.Totals.Outflow, 0.001)
	}
	both, err := repo.GetAllNormalized(ctx, s.budgetID, &model.TransactionFilter{CategoryIDs: []uuid.UUID{s.categoryID, s.category2}})
	require.NoError(t, err)
	require.Equal(t, 2, both.Total, "the payment is listed once")
	require.InDelta(t, 6500.30, both.Totals.Outflow, 0.001)
	facets, err := repo.GetFacets(ctx, s.budgetID, nil)
	require.NoError(t, err)
	counts := map[uuid.UUID]int{}
	for _, f := range facets.Categories {
		counts[f.ID] = f.Count
	}
	require.Equal(t, map[uuid.UUID]int{s.categoryID: 2, s.category2: 1, inflow: 1}, counts)
	detail, err := NewMonthReviewRepository(pool).MonthDetail(ctx, s.budgetID, s.categoryID, "2026-03")
	require.NoError(t, err)
	require.Len(t, detail.Transactions, 2)
	require.InDelta(t, -1800.10, detail.Transactions[0].Amount, 0.001)

	// The chat agent's own role sees the same share of it.
	tx, err := pool.Begin(ctx)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback(ctx) }()
	_, err = tx.Exec(ctx, `SELECT set_config('app.budget_id',$1,true)`, s.budgetID.String())
	require.NoError(t, err)
	_, err = tx.Exec(ctx, `SET LOCAL ROLE pennywise_agent_ro`)
	require.NoError(t, err)
	var seen, activity float64
	require.NoError(t, tx.QueryRow(ctx, `SELECT (SELECT sum(amount) FROM transaction_lines WHERE category_id=$1),
 (SELECT monthly_activity FROM category_balances_by_month WHERE category_id=$1 AND month='2026-03')`, s.category2).Scan(&seen, &activity))
	require.InDelta(t, -4200.20, seen, 0.001)
	require.InDelta(t, -4200.20, activity, 0.001)
	require.NoError(t, tx.Rollback(ctx))

	// A writer that forgets the parts is refused, not left inconsistent.
	for name, sql := range map[string]string{
		"amount":       `UPDATE transactions SET amount=-7000 WHERE id=$1`,
		"category":     `UPDATE transactions SET category_id=NULL WHERE id=$1`,
		"one part":     `UPDATE transactions SET category_parts=category_parts-0 WHERE id=$1`,
		"empty":        `UPDATE transactions SET category_parts='[]' WHERE id=$1`,
		"not a list":   `UPDATE transactions SET category_parts='{}' WHERE id=$1`,
		"now transfer": `UPDATE transactions SET transfer_account_id=account_id WHERE id=$1`,
	} {
		_, err := pool.Exec(ctx, sql, shop.ID)
		require.Error(t, err, name)
	}

	undo := func(original uuid.UUID) error {
		return NewDBTxn(pool).Do(ctx, func(ctx context.Context) error {
			steps, err := a.TransactionInverse(ctx, s.budgetID, original)
			if err != nil {
				return err
			}
			return a.Do(ctx, model.AuditOperation{ID: uuid.New(), BudgetID: s.budgetID, Kind: "UNDO", Reverses: &original}, func(ctx context.Context) error {
				return a.RestoreTransactions(ctx, s.budgetID, steps)
			})
		})
	}
	require.NoError(t, undo(op.ID))
	undone, spent := measure()
	same(before, undone)
	require.InDelta(t, -6500.30, spent[s.categoryID], 0.001)
	saved, err = repo.GetById(ctx, s.budgetID, shop.ID)
	require.NoError(t, err)
	require.Nil(t, saved.CategoryParts)

	// An undo that would bring back a deleted category is refused.
	again := model.AuditOperation{ID: uuid.New(), BudgetID: s.budgetID, Kind: "UPDATE_TRANSACTION"}
	require.NoError(t, a.Do(ctx, again, func(ctx context.Context) error { return repo.Update(ctx, s.budgetID, shop.ID, split) }))
	removed := model.AuditOperation{ID: uuid.New(), BudgetID: s.budgetID, Kind: "UPDATE_TRANSACTION"}
	require.NoError(t, a.Do(ctx, removed, func(ctx context.Context) error {
		return repo.Update(ctx, s.budgetID, shop.ID, newTxn(s, "2026-03-10", -6000.30))
	}))
	exec(`UPDATE categories SET deleted=true WHERE id=$1`, s.category2)
	require.ErrorIs(t, undo(removed.ID), repository.ErrAuditConflict)
}

// Money coming back is filed the way the payment was.
func TestSplitRefundCategory(t *testing.T) {
	ctx := context.Background()
	pool, repo, s := setup(t)
	expected := NewExpectedPaymentRepository(pool)
	a := NewAudit(pool)
	purchase := newTxn(s, "2026-03-10", -6000)
	purchase.CategoryParts = model.CategoryParts{{CategoryID: s.categoryID, Amount: -4200}, {CategoryID: s.category2, Amount: -1800}}
	paid := mustCreate(t, repo, purchase)

	var choose *uuid.UUID
	var refused error
	refund := func(amount float64) *model.Transaction {
		t.Helper()
		in := newTxn(s, "2026-03-12", amount)
		in.CategoryID = nil
		credit := mustCreate(t, repo, in)
		op := model.AuditOperation{ID: uuid.New(), BudgetID: s.budgetID, Kind: "EXPECTED"}
		id := uuid.New()
		refused = a.Do(ctx, op, func(ctx context.Context) error {
			if _, err := a.Executor(ctx).Exec(ctx, `INSERT INTO expected_payments(id,budget_id,kind,party,amount,transaction_id) VALUES($1,$2,'refund','Shop',$3,$4)`, id, s.budgetID, amount, paid.ID); err != nil {
				return err
			}
			return expected.MatchExpected(ctx, op, id, credit.ID, true, choose)
		})
		if choose == nil {
			require.NoError(t, refused)
		}
		out, err := repo.GetById(ctx, s.budgetID, credit.ID)
		require.NoError(t, err)
		return out
	}
	full := refund(6000)
	require.Equal(t, model.CategoryParts{{CategoryID: s.categoryID, Amount: 4200}, {CategoryID: s.category2, Amount: 1800}}, full.CategoryParts)
	part := refund(1800)
	require.Nil(t, part.CategoryParts)
	require.Equal(t, s.category2, *part.CategoryID)
	require.Nil(t, refund(1000).CategoryID, "it fits no part, so a person says")
	rounded := refund(5999.60)
	require.Equal(t, model.CategoryParts{{CategoryID: s.categoryID, Amount: 4199.60}, {CategoryID: s.category2, Amount: 1800}}, rounded.CategoryParts)

	choose = &s.category2
	chosen := refund(1000)
	require.NoError(t, refused)
	require.Equal(t, s.category2, *chosen.CategoryID)
	require.Nil(t, chosen.CategoryParts)
	stranger := uuid.New()
	choose = &stranger
	require.Nil(t, refund(1000).CategoryID)
	require.ErrorIs(t, refused, repository.ErrNotFound, "only one of the purchase's categories can be chosen")

	// The credit a bank posts for an EMI conversion cancels every part.
	in := newTxn(s, "2026-03-11", 6000.40)
	in.CategoryID = nil
	credit, plan := mustCreate(t, repo, in), uuid.New()
	_, err := pool.Exec(ctx, `INSERT INTO emi_plans(id,budget_id,purchase_id,months,instalment,first_date) VALUES($1,$2,$3,6,1050,'2026-04-10')`, plan, s.budgetID, paid.ID)
	require.NoError(t, err)
	op := model.AuditOperation{ID: uuid.New(), BudgetID: s.budgetID, Kind: "EMI"}
	require.NoError(t, a.Do(ctx, op, func(ctx context.Context) error {
		return NewEMIPlanRepository(pool).SetCredit(ctx, op, plan, &credit.ID, true)
	}))
	saved, err := repo.GetById(ctx, s.budgetID, credit.ID)
	require.NoError(t, err)
	require.Equal(t, model.CategoryParts{{CategoryID: s.categoryID, Amount: 4200.40}, {CategoryID: s.category2, Amount: 1800}}, saved.CategoryParts)
	plans, err := NewEMIPlanRepository(pool).EMIPlans(ctx, s.budgetID, &paid.ID, "2026-04-01")
	require.NoError(t, err)
	require.Equal(t, purchase.CategoryParts, plans[0].Purchase.CategoryParts)
}

func TestSplitKeepsLearnedCategory(t *testing.T) {
	ctx := context.Background()
	pool, _, s := setup(t)
	aliases := NewCounterpartyAliasRepository(pool)
	confirm := model.CounterpartyAliasConfirm{BudgetID: s.budgetID, Channel: "CARD", Merchant: "shop", PayeeID: s.payeeID, CategoryID: &s.categoryID}
	category := func() (out *uuid.UUID) {
		t.Helper()
		require.NoError(t, pool.QueryRow(ctx, `SELECT category_id FROM counterparty_aliases WHERE budget_id=$1`, s.budgetID).Scan(&out))
		return out
	}
	require.NoError(t, aliases.Confirm(ctx, confirm))
	confirm.CategoryID, confirm.Split = nil, true
	require.NoError(t, aliases.Confirm(ctx, confirm))
	require.Equal(t, s.categoryID, *category())
	confirm.PayeeID = s.payee2ID
	require.NoError(t, aliases.Confirm(ctx, confirm))
	require.Nil(t, category(), "another payee's category isn't this one's")
}
