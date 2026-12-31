package postgres

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestUnlinkAndSettleLoans(t *testing.T) {
	ctx := context.Background()
	m := newMoneyBudget(t)
	b, other := m.budgetID, uuid.New()
	addAccount(t, m.pool, b, other, "Top up", "loan")
	mustExec(t, m.pool, `INSERT INTO loan_metadata(account_id,interest_rate,original_balance,monthly_payment,loan_start_date)
 VALUES ($1,8,50000,300,'2026-01-01'),($2,9,20000,100,'2026-01-01')`, m.loan, other)
	repo := NewLoanLinks(m.pool)
	audited := m.audited
	links := func() model.LoanLinks {
		t.Helper()
		state, err := repo.Links(ctx, b)
		require.NoError(t, err)
		return state
	}
	split := func(kind, date string) error {
		s := model.LoanSplit{Kind: kind, Revision: links().Revision, SourceID: m.loan, EffectiveOn: date, Parts: []model.LoanPart{{AccountID: m.loan}, {AccountID: other}}}
		return audited(func(ctx context.Context, op model.AuditOperation) error { return second(repo.SaveSplit(ctx, op, s)) })
	}
	input := func(account uuid.UUID) model.LoanBalanceInput {
		t.Helper()
		rows, err := NewReportRepository(m.pool).GetLoanBalanceInputs(ctx, model.ReportParams{BudgetID: b, End: "2026-12-01", AccountIDs: []uuid.UUID{account}})
		require.NoError(t, err)
		require.Len(t, rows, 1)
		return rows[0]
	}
	for _, date := range []string{"2026-02-01", "2026-03-01", "2026-04-01"} {
		m.transferPair(t, m.checking, m.loan, &m.categories[0], date, -400)
	}
	require.ErrorIs(t, split("unlink", "2026-03-01"), repository.ErrAuditConflict, "nothing is linked yet")
	require.NoError(t, split("link", "2026-02-01"))
	require.NoError(t, split("unlink", "2026-03-15"))
	require.Equal(t, map[string]float64{"2026-02": 300, "2026-03": 300, "2026-04": 400}, input(m.loan).Payments)
	require.Equal(t, map[string]float64{"2026-02": 100, "2026-03": 100}, input(other).Payments)
	require.Equal(t, "2026-03-15", *links().Plans[0].EndedOn)

	// Linking again can't reach back into the earlier period.
	require.ErrorIs(t, split("link", "2026-03-01"), repository.ErrAuditConflict)
	require.NoError(t, split("link", "2026-04-01"))
	require.Equal(t, map[string]float64{"2026-02": 300, "2026-03": 300, "2026-04": 300}, input(m.loan).Payments)
	require.Len(t, links().Plans, 2)

	settle := func(date string) error {
		return audited(func(ctx context.Context, op model.AuditOperation) error {
			return repo.SaveSettlement(ctx, op, model.LoanSettlement{AccountID: other, SettledOn: date, Principal: 19000, Interest: 40, Charges: 500, Reference: "NOC 7", Calculated: 19100})
		})
	}
	reopen := func() error {
		return audited(func(ctx context.Context, op model.AuditOperation) error { return repo.ReopenLoan(ctx, op, other) })
	}
	require.ErrorIs(t, settle("2026-03-20"), repository.ErrAuditConflict, "a later payment exists")
	rules := NewRecurringTransactionRepository(m.pool)
	end := model.Date("2026-04-01")
	rule, err := rules.Create(ctx, b, model.RecurringTransaction{
		Name: "Top up EMI", AccountID: other, Amount: 100, Frequency: model.RecurringFrequencyMonthly, IntervalCount: 1, NextDate: end, EndDate: &end,
	})
	require.NoError(t, err)
	require.ErrorIs(t, settle("2026-04-20"), repository.ErrAuditConflict, "a recurring payment is still to come")
	moved, err := rules.MarkRun(ctx, *rule, "2026-05-01")
	require.NoError(t, err)
	require.True(t, moved)
	require.NoError(t, settle("2026-04-20"), "a finished rule pays nothing more")
	require.Equal(t, "2026-04-20", *input(other).SettledOn)
	require.Equal(t, 19100., links().Settlements[0].Calculated)
	m.transferPair(t, m.checking, m.loan, &m.categories[0], "2026-05-01", -300)
	require.Equal(t, 300., input(m.loan).Payments["2026-05"], "the other loan pays alone again")
	require.NotContains(t, input(other).Payments, "2026-05")

	var closed bool
	accounts := NewAccountRepository(m.pool)
	_, err = accounts.Update(ctx, b, other, model.Account{Name: "Top up", Closed: false})
	require.ErrorIs(t, err, repository.ErrInUse)
	require.NoError(t, reopen())
	require.NoError(t, m.pool.QueryRow(ctx, `SELECT closed FROM accounts WHERE id=$1`, other).Scan(&closed))
	require.False(t, closed)
	require.Nil(t, input(other).SettledOn)
	require.Nil(t, links().Plans[0].EndedOn, "the link comes back")
	require.ErrorIs(t, reopen(), repository.ErrAuditConflict)
}
