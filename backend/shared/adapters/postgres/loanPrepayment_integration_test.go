package postgres

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestLoanPrepayments(t *testing.T) {
	ctx := context.Background()
	m := newMoneyBudget(t)
	b, other := m.budgetID, uuid.New()
	exec := func(sql string, args ...any) {
		t.Helper()
		_, err := m.pool.Exec(ctx, sql, args...)
		require.NoError(t, err)
	}
	exec(`INSERT INTO accounts(id,budget_id,name,type) VALUES($1,$2,'Top up','loan')`, other, b)
	exec(`INSERT INTO loan_metadata(account_id,interest_rate,original_balance,monthly_payment,loan_start_date)
 VALUES ($1,8,50000,300,'2026-01-01'),($2,9,20000,100,'2026-01-01')`, m.loan, other)
	repo := NewLoanLinks(m.pool)
	report := NewReportRepository(m.pool)
	m.transferPair(t, m.checking, m.loan, &m.categories[0], "2026-02-01", -300)
	m.transferPair(t, m.checking, m.loan, &m.categories[0], "2026-02-20", -5000)
	m.transferPair(t, m.checking, m.loan, &m.categories[0], "2026-03-01", -1300)

	audited := func(work func(context.Context, model.AuditOperation) error) error {
		op := model.AuditOperation{ID: uuid.New(), BudgetID: b, Kind: "TEST"}
		return NewAudit(m.pool).Do(ctx, op, func(ctx context.Context) error { return work(ctx, op) })
	}
	save := func(p model.LoanPrepayment) error {
		return audited(func(ctx context.Context, op model.AuditOperation) error { return repo.SavePrepayment(ctx, op, p) })
	}
	postings := func(account uuid.UUID) []model.LoanPosting {
		t.Helper()
		rows, err := repo.Postings(ctx, b, account)
		require.NoError(t, err)
		return rows
	}
	input := func(account uuid.UUID) model.LoanBalanceInput {
		t.Helper()
		rows, err := report.GetLoanBalanceInputs(ctx, b, "2026-06-01", []uuid.UUID{account})
		require.NoError(t, err)
		require.Len(t, rows, 1)
		return rows[0]
	}

	rows := postings(m.loan)
	require.Len(t, rows, 3)
	require.Equal(t, []float64{1000, 5000, 0}, []float64{rows[0].Suggested, rows[1].Suggested, rows[2].Suggested})
	march, extra := rows[0], rows[1]

	// All of one payment: a shorter term leaves the terms alone.
	whole := 5000.
	require.NoError(t, save(model.LoanPrepayment{AccountID: m.loan, PaymentID: extra.ID, Version: extra.Version, Amount: &whole, Effect: "term"}))
	// Part of another: the rest stays the EMI.
	part := 1000.
	require.NoError(t, save(model.LoanPrepayment{AccountID: m.loan, PaymentID: march.ID, Version: march.Version, Amount: &part, Effect: "emi", EMI: 250, EMIFrom: "2026-04-01"}))
	loan := input(m.loan)
	require.Equal(t, map[string]float64{"2026-02": 300, "2026-03": 300}, loan.Payments)
	require.Equal(t, []model.LoanPrepaid{{Date: "2026-02-20", Amount: 5000}, {Date: "2026-03-01", Amount: 1000}}, loan.Prepayments)
	require.Len(t, loan.Terms, 2)
	require.Equal(t, model.LoanTerm{EffectiveOn: "2026-04-01", Amount: 250, Rate: 8}, loan.Terms[1])
	rows = postings(m.loan)
	require.Equal(t, "emi", rows[0].Effect)
	require.Equal(t, 250., rows[0].EMI)
	require.Equal(t, "2026-04-01", rows[0].EMIFrom)
	require.Zero(t, rows[0].Suggested)

	tooMuch := 1300.01
	require.ErrorIs(t, save(model.LoanPrepayment{AccountID: m.loan, PaymentID: march.ID, Version: march.Version, Amount: &tooMuch, Effect: "term"}), repository.ErrAuditConflict)
	require.ErrorIs(t, save(model.LoanPrepayment{AccountID: m.loan, PaymentID: march.ID, Version: march.Version, Effect: "emi", EMI: 250, EMIFrom: "2026-03-01"}), repository.ErrAuditConflict)
	require.ErrorIs(t, save(model.LoanPrepayment{AccountID: m.loan, PaymentID: march.ID, Version: march.Version + 1, Effect: "term"}), repository.ErrAuditConflict)
	require.ErrorIs(t, save(model.LoanPrepayment{AccountID: other, PaymentID: march.ID, Version: march.Version, Effect: "term"}), repository.ErrAuditConflict)
	require.Len(t, input(m.loan).Terms, 2, "a refused change keeps the earlier one")

	// The lowered EMI goes when its payment does, and comes back with it.
	exec(`UPDATE transactions SET deleted=TRUE WHERE id=$1`, march.ID)
	require.Len(t, input(m.loan).Terms, 1)
	require.Len(t, input(m.loan).Prepayments, 1)
	exec(`UPDATE transactions SET deleted=FALSE WHERE id=$1`, march.ID)
	require.Len(t, input(m.loan).Terms, 2)

	// It gives way to an existing change on that date, then hands it back.
	require.NoError(t, audited(func(ctx context.Context, op model.AuditOperation) error {
		return repo.RemovePrepayment(ctx, op, m.loan, march.ID)
	}))
	require.Len(t, input(m.loan).Terms, 1)
	state, err := repo.Links(ctx, b)
	require.NoError(t, err)
	require.NoError(t, audited(func(ctx context.Context, op model.AuditOperation) error {
		return second(repo.SaveSplit(ctx, op, model.LoanSplit{Kind: "terms", Revision: state.Revision, SourceID: m.loan, EffectiveOn: "2026-04-01",
			Parts: []model.LoanPart{{AccountID: m.loan, Amount: 310, Rate: 8.5}}}))
	}))
	require.NoError(t, save(model.LoanPrepayment{AccountID: m.loan, PaymentID: march.ID, Version: march.Version, Amount: &part, Effect: "emi", EMI: 260, EMIFrom: "2026-04-01"}))
	require.Equal(t, model.LoanTerm{EffectiveOn: "2026-04-01", Amount: 260, Rate: 8.5}, input(m.loan).Terms[1])
	require.NoError(t, save(model.LoanPrepayment{AccountID: m.loan, PaymentID: march.ID, Version: march.Version, Amount: &part, Effect: "term"}))
	require.Equal(t, model.LoanTerm{EffectiveOn: "2026-04-01", Amount: 310, Rate: 8.5}, input(m.loan).Terms[1])
	removeTwice := func(ctx context.Context, op model.AuditOperation) error {
		return repo.RemovePrepayment(ctx, op, m.loan, march.ID)
	}
	require.NoError(t, audited(removeTwice))
	require.ErrorIs(t, audited(removeTwice), repository.ErrNotFound)
}

// One debit on the linked source account that prepays the other loan.
func TestLinkedLoanPrepayment(t *testing.T) {
	ctx := context.Background()
	m := newMoneyBudget(t)
	b, other := m.budgetID, uuid.New()
	_, err := m.pool.Exec(ctx, `INSERT INTO accounts(id,budget_id,name,type) VALUES($1,$2,'Top up','loan')`, other, b)
	require.NoError(t, err)
	_, err = m.pool.Exec(ctx, `INSERT INTO loan_metadata(account_id,interest_rate,original_balance,monthly_payment,loan_start_date)
 VALUES ($1,8,50000,300,'2026-01-01'),($2,9,20000,100,'2026-01-01')`, m.loan, other)
	require.NoError(t, err)
	repo := NewLoanLinks(m.pool)
	audited := func(work func(context.Context, model.AuditOperation) error) error {
		op := model.AuditOperation{ID: uuid.New(), BudgetID: b, Kind: "TEST"}
		return NewAudit(m.pool).Do(ctx, op, func(ctx context.Context) error { return work(ctx, op) })
	}
	require.NoError(t, audited(func(ctx context.Context, op model.AuditOperation) error {
		return second(repo.SaveSplit(ctx, op, model.LoanSplit{Kind: "link", SourceID: m.loan, EffectiveOn: "2026-01-01", Parts: []model.LoanPart{{AccountID: m.loan}, {AccountID: other}}}))
	}))
	m.transferPair(t, m.checking, m.loan, &m.categories[0], "2026-02-10", -7000)
	state, err := repo.Links(ctx, b)
	require.NoError(t, err)
	require.True(t, state.Payments[0].Review)
	p := state.Payments[0]
	mark := model.LoanPrepayment{AccountID: other, PaymentID: p.ID, Version: p.Version, Effect: "emi", EMI: 70, EMIFrom: "2026-03-01",
		Revision: state.Revision, Parts: []model.LoanPart{{AccountID: m.loan}, {AccountID: other, Amount: 7000}}}
	require.NoError(t, audited(func(ctx context.Context, op model.AuditOperation) error { return repo.SavePrepayment(ctx, op, mark) }))
	loans, err := NewReportRepository(m.pool).GetLoanBalanceInputs(ctx, b, "2026-06-01", nil)
	require.NoError(t, err)
	for _, loan := range loans {
		require.Empty(t, loan.Payments, "neither loan has a recorded EMI")
		if loan.AccountID == other {
			require.Equal(t, []model.LoanPrepaid{{Date: "2026-02-10", Amount: 7000}}, loan.Prepayments)
		} else {
			require.Empty(t, loan.Prepayments)
		}
	}
	// The combined EMI now expects the lower share.
	m.transferPair(t, m.checking, m.loan, &m.categories[0], "2026-03-01", -370)
	state, err = repo.Links(ctx, b)
	require.NoError(t, err)
	require.False(t, state.Payments[0].Review)
	require.False(t, state.Payments[1].Review)
}
