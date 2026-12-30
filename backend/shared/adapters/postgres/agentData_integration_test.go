package postgres

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestAgentConnections(t *testing.T) {
	ctx := context.Background()
	m := newMoneyBudget(t)
	user, other := uuid.New(), uuid.New()
	_, err := m.pool.Exec(ctx, `INSERT INTO auth_users(id) VALUES($1),($2)`, user, other)
	require.NoError(t, err)
	repo := NewAgentConnectionRepository(m.pool)
	hash := uuid.NewString()
	made, err := repo.Create(ctx, model.AgentConnection{BudgetID: m.budgetID, UserID: user, Name: "Claude Code", KeyHash: hash, KeyHint: "wxyz", Access: model.AgentAccessRead, Privacy: model.AgentPrivacyRedacted})
	require.NoError(t, err)
	require.Nil(t, made.LastUsedAt)

	used, err := repo.Use(ctx, hash)
	require.NoError(t, err)
	require.Equal(t, made.ID, used.ID)
	require.NotNil(t, used.LastUsedAt)

	changed := *made
	changed.Name, changed.Privacy = "Codex", model.AgentPrivacyTotals
	stranger := changed
	stranger.UserID = other
	_, err = repo.Update(ctx, stranger)
	require.ErrorIs(t, err, repository.ErrNotFound, "only its owner changes it")
	require.ErrorIs(t, repo.Revoke(ctx, other, made.ID), repository.ErrNotFound)
	after, err := repo.Update(ctx, changed)
	require.NoError(t, err)
	require.Equal(t, model.AgentPrivacyTotals, after.Privacy)
	list, err := repo.List(ctx, m.budgetID, user)
	require.NoError(t, err)
	require.Len(t, list, 1)
	list, err = repo.List(ctx, m.budgetID, other)
	require.NoError(t, err)
	require.Empty(t, list)

	require.NoError(t, repo.Revoke(ctx, user, made.ID))
	_, err = repo.Use(ctx, hash)
	require.ErrorIs(t, err, repository.ErrNotFound)
	_, err = repo.Update(ctx, changed)
	require.ErrorIs(t, err, repository.ErrNotFound)
	list, err = repo.List(ctx, m.budgetID, user)
	require.NoError(t, err)
	require.Empty(t, list)

	var allowed bool
	require.NoError(t, m.pool.QueryRow(ctx, `SELECT has_table_privilege('pennywise_agent_ro','agent_connections','SELECT')`).Scan(&allowed))
	require.False(t, allowed, "the chat agent's role can't read keys")
}

// The tools must give the same figures as the cash flow report.
func TestAgentSummaryMatchesCashFlow(t *testing.T) {
	ctx := context.Background()
	m := newMoneyBudget(t)
	food, fun := m.categories[0], m.categories[1]
	m.create(t, m.txn(m.checking, &food, "2026-01-05", -100))
	m.create(t, m.txn(m.checking, &food, "2026-01-31", 30)) // a refund
	m.create(t, m.txn(m.savings, &fun, "2026-02-01", -50))
	m.create(t, m.txn(m.checking, nil, "2026-02-03", -7))
	m.create(t, m.txn(m.checking, &m.inflowID, "2026-01-01", 900))
	m.create(t, m.txn(m.loan, nil, "2026-01-09", -4000)) // off budget
	rejected := m.txn(m.checking, &food, "2026-01-06", -999)
	rejected.Status = model.TransactionStatusRejected
	m.create(t, rejected)
	split := m.create(t, m.txn(m.checking, &food, "2026-02-10", -60))
	tag := uuid.New()
	_, err := m.pool.Exec(ctx, `INSERT INTO tags(id,name,budget_id) VALUES($1,'Trip',$2)`, tag, m.budgetID)
	require.NoError(t, err)
	_, err = m.pool.Exec(ctx, `UPDATE transactions SET tag_ids=ARRAY[$2::uuid],category_parts=jsonb_build_array(
 jsonb_build_object('categoryId',$3::text,'amount',-40),jsonb_build_object('categoryId',$4::text,'amount',-20)) WHERE id=$1`, split.ID, tag, food, fun)
	require.NoError(t, err)
	moved := m.txn(m.checking, nil, "2026-01-20", -500)
	moved.TransferAccountID = &m.savings
	m.create(t, moved)

	repo, reports := NewAgentDataRepository(m.pool), NewReportRepository(m.pool)
	sum := func(q model.MoneySummaryQuery) []model.MoneySummaryRow {
		t.Helper()
		if q.StartDate == "" {
			q.StartDate, q.EndDate = "2026-01-01", "2026-02-28"
		}
		rows, err := repo.Summarize(ctx, m.budgetID, q)
		require.NoError(t, err)
		return rows
	}

	report, err := reports.GetCashFlowSpendingRows(ctx, model.ReportParams{BudgetID: m.budgetID, Start: "2026-01-01", End: "2026-03-01"})
	require.NoError(t, err)
	want := map[uuid.UUID]float64{}
	for _, row := range report {
		want[row.CategoryID] -= row.Net
	}
	got := map[uuid.UUID]float64{}
	for _, row := range sum(model.MoneySummaryQuery{Flow: model.MoneySpending, GroupBy: model.GroupByCategory}) {
		id := uuid.Nil
		if row.ID != nil {
			id = *row.ID
		}
		got[id] = row.Amount
	}
	require.Equal(t, want, got)
	require.Equal(t, map[uuid.UUID]float64{food: 110, fun: 70, uuid.Nil: 7}, got)

	total := sum(model.MoneySummaryQuery{Flow: model.MoneySpending})
	require.Equal(t, []model.MoneySummaryRow{{Amount: 187, Count: 5}}, total, "a split payment counts once")
	income := sum(model.MoneySummaryQuery{Flow: model.MoneyIncome})
	require.Equal(t, []model.MoneySummaryRow{{Amount: 900, Count: 1}}, income)
	months := sum(model.MoneySummaryQuery{Flow: model.MoneySpending, GroupBy: model.GroupByMonth})
	require.Equal(t, []model.MoneySummaryRow{{Month: "2026-01", Amount: 70, Count: 2}, {Month: "2026-02", Amount: 117, Count: 3}}, months)
	tagged := sum(model.MoneySummaryQuery{Flow: model.MoneySpending, TagIDs: []uuid.UUID{tag}, CategoryIDs: []uuid.UUID{fun}})
	require.Equal(t, []model.MoneySummaryRow{{Amount: 20, Count: 1}}, tagged, "only that part of a split")
	byMonth := map[string]float64{}
	for _, row := range sum(model.MoneySummaryQuery{Flow: model.MoneySpending, GroupBy: model.GroupByCategoryMonth}) {
		if row.ID != nil && *row.ID == food {
			byMonth[row.Month] = row.Amount
		}
	}
	require.Equal(t, map[string]float64{"2026-01": 70, "2026-02": 40}, byMonth)
	usual := sum(model.MoneySummaryQuery{Flow: model.MoneySpending, GroupBy: model.GroupByPayee})
	require.NotNil(t, usual[0].CategoryID, "where it is filed most often")
	found, err := repo.TransactionsByID(ctx, m.budgetID, split.ID.String()[:8])
	require.NoError(t, err)
	require.Equal(t, []uuid.UUID{split.ID}, found)
	found, err = repo.TransactionsByID(ctx, uuid.New(), split.ID.String()[:8])
	require.NoError(t, err)
	require.Empty(t, found, "another budget's")
	require.Len(t, sum(model.MoneySummaryQuery{Flow: model.MoneySpending, GroupBy: model.GroupByTag}), 2)
	require.Empty(t, sum(model.MoneySummaryQuery{Flow: model.MoneySpending, GroupBy: model.GroupByPayee, PayeeIDs: []uuid.UUID{uuid.New()}}))
	for _, by := range []model.MoneyGrouping{model.GroupByAccount, model.GroupByCategoryGroup, model.GroupByPayee} {
		added := 0.0
		for _, row := range sum(model.MoneySummaryQuery{Flow: model.MoneySpending, GroupBy: by}) {
			added += row.Amount
		}
		require.InDelta(t, 187, added, 0.001, by)
	}
	day := sum(model.MoneySummaryQuery{Flow: model.MoneySpending, StartDate: "2026-01-05", EndDate: "2026-01-05"})
	require.Equal(t, 100.0, day[0].Amount, "both ends count")

	names, err := repo.Names(ctx, m.budgetID)
	require.NoError(t, err)
	kinds := map[model.NamedKind]int{}
	for _, n := range names {
		kinds[n.Kind]++
		if n.Kind == model.NamedCategory {
			require.Equal(t, m.groupID, *n.ParentID)
		}
	}
	require.Equal(t, map[model.NamedKind]int{model.NamedAccount: 3, model.NamedGroup: 1, model.NamedCategory: 4, model.NamedPayee: 4, model.NamedTag: 1}, kinds)

	low, high, moneyIn := 40.0, 60.0, false
	page, err := m.txns.GetAllNormalized(ctx, m.budgetID, &model.TransactionFilter{MinAmount: &low, MaxAmount: &high, MoneyIn: &moneyIn})
	require.NoError(t, err)
	require.Equal(t, 2, page.Total, "50 and 60, whatever their sign")
	page, err = m.txns.GetAllNormalized(ctx, m.budgetID, &model.TransactionFilter{AccountIDs: []uuid.UUID{m.checking}, MoneyIn: &moneyIn, NoTransfers: true, LargestFirst: true, Limit: 3})
	require.NoError(t, err)
	sizes := []float64{}
	for _, txn := range page.Data {
		sizes = append(sizes, txn.Amount)
	}
	require.Equal(t, []float64{-999, -100, -60}, sizes, "without the 500 moved to savings")
	require.Empty(t, page.Pagination.NextCursor)

	_, err = m.pool.Exec(ctx, `UPDATE transactions SET note='Birthday dinner' WHERE id=$1`, split.ID)
	require.NoError(t, err)
	words := "birthday"
	page, err = m.txns.GetAllNormalized(ctx, m.budgetID, &model.TransactionFilter{Search: &words})
	require.NoError(t, err)
	require.Equal(t, 1, page.Total)
	require.Equal(t, split.ID, page.Data[0].ID)
	var payee string
	require.NoError(t, m.pool.QueryRow(ctx, `SELECT p.name FROM payees p JOIN transactions t ON t.payee_id=p.id WHERE t.id=$1`, split.ID).Scan(&payee))
	page, err = m.txns.GetAllNormalized(ctx, m.budgetID, &model.TransactionFilter{Search: &payee})
	require.NoError(t, err)
	require.NotZero(t, page.Total, "or the payee's name")
}
