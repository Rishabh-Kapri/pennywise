package postgres

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestLinkedLoans(t *testing.T) {
	ctx := context.Background()
	m := newMoneyBudget(t)
	b := m.budgetID
	other := uuid.New()
	addAccount(t, m.pool, b, other, "Top up", "loan")
	mustExec(t, m.pool, `INSERT INTO loan_metadata(account_id,interest_rate,original_balance,monthly_payment,loan_start_date)
 VALUES ($1,7.2,5000,300,'2026-01-01'),($2,8,2000,100,'2026-01-01')`, m.loan, other)
	m.transferPair(t, m.checking, m.loan, &m.categories[0], "2026-02-01", -300)
	m.transferPair(t, m.checking, m.loan, &m.categories[0], "2026-03-01", -310)
	repo := NewLoanLinks(m.pool)
	report := NewReportRepository(m.pool)
	plan := model.LoanSplit{SourceID: m.loan, Kind: "terms", EffectiveOn: "2026-02-01", Parts: []model.LoanPart{{AccountID: m.loan, Amount: 200, Rate: 7.2}, {AccountID: other, Amount: 100, Rate: 8}}}
	save := func() error {
		op := model.AuditOperation{ID: uuid.New(), BudgetID: b, Kind: "SET_LOAN_SPLIT"}
		return NewAudit(m.pool).Do(ctx, op, func(ctx context.Context) error { return second(repo.SaveSplit(ctx, op, plan)) })
	}
	require.NoError(t, save())
	require.ErrorIs(t, save(), repository.ErrAuditConflict)
	state, err := repo.Links(ctx, b)
	require.NoError(t, err)
	require.Len(t, state.Plans, 1)
	require.Len(t, state.Payments, 2)
	missed := state.Payments[0]
	require.True(t, missed.Review)
	require.False(t, state.Payments[1].Review)
	check := func(account uuid.UUID, feb, mar float64) {
		t.Helper()
		result, err := report.GetLoanBalanceInputs(ctx, model.ReportParams{BudgetID: b, End: "2026-04-01", AccountIDs: []uuid.UUID{account}})
		require.NoError(t, err)
		require.Len(t, result, 1)
		require.Equal(t, feb, result[0].Payments["2026-02"])
		require.Equal(t, mar, result[0].Payments["2026-03"])
		require.Equal(t, "2026-01-01", result[0].Terms[0].EffectiveOn)
	}
	check(m.loan, 200, 0)
	check(other, 100, 0)
	plan.Revision = state.Revision
	plan.PaymentID = &missed.ID
	plan.PaymentVersion = missed.Version
	plan.EffectiveOn = missed.Date
	require.ErrorIs(t, save(), repository.ErrAuditConflict)
	plan.Parts[0].Amount = 210
	require.NoError(t, save())
	check(m.loan, 200, 210)
	check(other, 100, 100)
	flows, err := report.GetTransferFlowRows(ctx, model.ReportParams{BudgetID: b, Start: "2026-02-01", End: "2026-04-01"})
	require.NoError(t, err)
	require.Len(t, flows, 4)
	var total float64
	for _, f := range flows {
		total += f.Out
	}
	require.Equal(t, 610., total)
	// A payment shared by two loans shows only the filtered loan's part.
	flows, err = report.GetTransferFlowRows(ctx, model.ReportParams{BudgetID: b, Start: "2026-02-01", End: "2026-04-01", AccountIDs: []uuid.UUID{other}})
	require.NoError(t, err)
	require.Len(t, flows, 2)
	for _, f := range flows {
		require.Equal(t, other, f.AccountID)
		require.Equal(t, 100., f.Out)
	}
	var impact float64
	require.NoError(t, m.pool.QueryRow(ctx, `SELECT sum(activity) FROM category_flows WHERE budget_id=$1 AND category_id=$2`, b, m.categories[0]).Scan(&impact))
	require.Equal(t, -610., impact)
	// Closing one linked loan must leave the other's terms editable.
	mustExec(t, m.pool, `UPDATE accounts SET closed=TRUE WHERE id=$1`, other)
	edit := func(change string) {
		t.Helper()
		mustExec(t, m.pool, `UPDATE transactions SET version=version+1,`+change+` WHERE id=$1`, missed.ID)
	}
	edit(`status='APPROVED'`)
	edit(`note='December EMI'`)
	check(m.loan, 200, 210)
	check(other, 100, 100)
	edit(`amount=320`)
	check(m.loan, 200, 0)
	check(other, 100, 0)
	state, err = repo.Links(ctx, b)
	require.NoError(t, err)
	require.True(t, state.Payments[0].Review)
	edit(`amount=310`)
	check(m.loan, 200, 210)
	check(other, 100, 100)
	// Move the payment so the rest of this test uses scheduled terms.
	edit(`date='2026-03-02'`)
	check(m.loan, 200, 0)
	check(other, 100, 0)

	// Each loan's own history decides its share; one change moves the total.
	term := func(kind, date string, account uuid.UUID, amount, rate float64) error {
		state, err := repo.Links(ctx, b)
		require.NoError(t, err)
		plan = model.LoanSplit{Kind: kind, Revision: state.Revision, SourceID: account, EffectiveOn: date, Parts: []model.LoanPart{{AccountID: account, Amount: amount, Rate: rate}}}
		return save()
	}
	require.NoError(t, term("terms", "2026-03-01", m.loan, 210, 7.5))
	check(m.loan, 200, 210)
	check(other, 100, 100)
	require.NoError(t, term("removed", "2026-03-01", m.loan, 0, 0))
	check(m.loan, 200, 0)

	// Terms on the first day belong to the loan itself, and can't be removed.
	require.NoError(t, term("terms", "2026-01-01", other, 120, 8.1))
	loan, err := NewLoanMetadataRepository(m.pool).GetByAccountId(ctx, b, other)
	require.NoError(t, err)
	require.Equal(t, 120., loan.MonthlyPayment)
	require.ErrorIs(t, term("removed", "2026-01-01", other, 0, 0), repository.ErrAuditConflict)
	require.ErrorIs(t, term("terms", "2025-12-31", other, 1, 1), repository.ErrAuditConflict)

	owed := 4500.
	saveCheck := func(budget uuid.UUID, amount *float64) error {
		op := model.AuditOperation{ID: uuid.New(), BudgetID: budget, Kind: "SET_LOAN_CHECK"}
		return NewAudit(m.pool).Do(ctx, op, func(ctx context.Context) error {
			return repo.SaveBalanceCheck(ctx, op, m.loan, "2026-03-31", amount)
		})
	}
	require.NoError(t, saveCheck(b, &owed))
	checks, err := repo.BalanceChecks(ctx, b, m.loan)
	require.NoError(t, err)
	require.Equal(t, []model.LoanBalanceCheck{{AsOf: "2026-03-31", Outstanding: 4500}}, checks)
	checks, err = repo.BalanceChecks(ctx, uuid.New(), m.loan)
	require.NoError(t, err)
	require.Empty(t, checks)
	require.NoError(t, saveCheck(b, nil))
	require.ErrorIs(t, saveCheck(b, nil), repository.ErrNotFound)
}

func TestSingleLoanHistoryAndLaterLink(t *testing.T) {
	ctx := context.Background()
	m := newMoneyBudget(t)
	b, other := m.budgetID, uuid.New()
	addAccount(t, m.pool, b, other, "Top up", "loan")
	mustExec(t, m.pool, `INSERT INTO loan_metadata(account_id,interest_rate,original_balance,monthly_payment,loan_start_date)
 VALUES ($1,7,5000,200,'2024-01-01'),($2,8,2000,100,'2026-02-01')`, m.loan, other)
	repo := NewLoanLinks(m.pool)
	report := NewReportRepository(m.pool)
	m.transferPair(t, m.checking, m.loan, &m.categories[0], "2026-01-05", -200)
	m.transferPair(t, m.checking, m.loan, &m.categories[0], "2026-02-05", -300)
	m.transferPair(t, m.checking, m.loan, &m.categories[0], "2026-03-05", -350)
	save := func(s model.LoanSplit) {
		t.Helper()
		state, err := repo.Links(ctx, b)
		require.NoError(t, err)
		s.Revision = state.Revision
		op := model.AuditOperation{ID: uuid.New(), BudgetID: b, Kind: "TEST"}
		require.NoError(t, NewAudit(m.pool).Do(ctx, op, func(ctx context.Context) error { return second(repo.SaveSplit(ctx, op, s)) }))
	}
	payments := func(id uuid.UUID) model.LoanBalanceInput {
		t.Helper()
		result, err := report.GetLoanBalanceInputs(ctx, model.ReportParams{BudgetID: b, End: "2026-04-01", AccountIDs: []uuid.UUID{id}})
		require.NoError(t, err)
		require.Len(t, result, 1)
		return result[0]
	}
	// A dated rate change on a single loan never sends its payments to review.
	save(model.LoanSplit{Kind: "terms", SourceID: m.loan, EffectiveOn: "2026-03-01", Parts: []model.LoanPart{{AccountID: m.loan, Amount: 250, Rate: 8.5}}})
	require.Equal(t, map[string]float64{"2026-01": 200, "2026-02": 300, "2026-03": 350}, payments(m.loan).Payments)

	// The top-up joins later. The March change made before linking still applies.
	save(model.LoanSplit{Kind: "link", SourceID: m.loan, EffectiveOn: "2026-02-01", Parts: []model.LoanPart{{AccountID: m.loan}, {AccountID: other}}})
	require.Equal(t, map[string]float64{"2026-01": 200, "2026-02": 200, "2026-03": 250}, payments(m.loan).Payments)
	require.Equal(t, map[string]float64{"2026-02": 100, "2026-03": 100}, payments(other).Payments)
	require.Len(t, payments(m.loan).Terms, 2)
}

func second(_ int64, err error) error { return err }

// The schedule's total matching the payment must not hide a lost correction.
func TestLoanSplitCorrectionWithTheScheduledTotalSurvivesEdits(t *testing.T) {
	ctx := context.Background()
	m := newMoneyBudget(t)
	b, other := m.budgetID, uuid.New()
	_, err := m.pool.Exec(ctx, `INSERT INTO accounts(id,budget_id,name,type) VALUES($1,$2,'Top up','loan')`, other, b)
	require.NoError(t, err)
	_, err = m.pool.Exec(ctx, `INSERT INTO loan_metadata(account_id,interest_rate,original_balance,monthly_payment,loan_start_date)
 VALUES ($1,7.2,5000,300,'2026-01-01'),($2,8,2000,100,'2026-01-01')`, m.loan, other)
	require.NoError(t, err)
	m.transferPair(t, m.checking, m.loan, &m.categories[0], "2026-02-01", -300)
	repo := NewLoanLinks(m.pool)
	save := func(home, topUp float64, payment *model.LoanPayment) {
		t.Helper()
		state, err := repo.Links(ctx, b)
		require.NoError(t, err)
		split := model.LoanSplit{Kind: "terms", Revision: state.Revision, SourceID: m.loan, EffectiveOn: "2026-02-01",
			Parts: []model.LoanPart{{AccountID: m.loan, Amount: home, Rate: 7.2}, {AccountID: other, Amount: topUp, Rate: 8}}}
		if payment != nil {
			split.PaymentID, split.PaymentVersion = &payment.ID, payment.Version
		}
		op := model.AuditOperation{ID: uuid.New(), BudgetID: b, Kind: "SET_LOAN_SPLIT"}
		require.NoError(t, NewAudit(m.pool).Do(ctx, op, func(ctx context.Context) error { return second(repo.SaveSplit(ctx, op, split)) }))
	}
	payment := func() model.LoanPayment {
		t.Helper()
		state, err := repo.Links(ctx, b)
		require.NoError(t, err)
		require.Len(t, state.Payments, 1)
		return state.Payments[0]
	}
	save(200, 100, nil)
	scheduled := payment()
	save(250, 50, &scheduled)
	_, err = m.pool.Exec(ctx, `UPDATE transactions SET version=version+1,status='APPROVED' WHERE id=$1`, scheduled.ID)
	require.NoError(t, err)
	got := payment()
	require.True(t, got.Manual)
	require.Equal(t, 250., got.Parts[0].Amount)
	require.Equal(t, 50., got.Parts[1].Amount)
	// A later correction made against the new version still wins.
	save(240, 60, &got)
	require.Equal(t, 240., payment().Parts[0].Amount)
}
