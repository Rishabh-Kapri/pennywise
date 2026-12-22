package postgres

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestBills(t *testing.T) {
	ctx := context.Background()
	m := newMoneyBudget(t)
	b := m.budgetID
	repo, rules := NewBillRepository(m.pool), NewRecurringTransactionRepository(m.pool)
	payee := func(name string) uuid.UUID {
		id := uuid.New()
		_, err := m.pool.Exec(ctx, `INSERT INTO payees(id,budget_id,name) VALUES($1,$2,$3)`, id, b, name)
		require.NoError(t, err)
		return id
	}
	pay := func(date string, amount float64, who uuid.UUID) uuid.UUID {
		id := uuid.New()
		_, err := m.pool.Exec(ctx, `INSERT INTO transactions(id,budget_id,account_id,date,amount,status,payee_id) VALUES($1,$2,$3,$4,$5,'APPROVED',$6)`,
			id, b, m.checking, date, amount, who)
		require.NoError(t, err)
		return id
	}
	list := func() []model.Bill {
		t.Helper()
		require.NoError(t, repo.MatchPayments(ctx, &b))
		bills, err := repo.Bills(ctx, b, "2026-01-01", "2026-03-20", "2026-12-31")
		require.NoError(t, err)
		return bills
	}
	do := func(fn func(context.Context, model.AuditOperation) error) error {
		op := model.AuditOperation{ID: uuid.New(), BudgetID: b, Kind: "TEST"}
		return NewAudit(m.pool).Do(ctx, op, func(ctx context.Context) error { return fn(ctx, op) })
	}
	power := payee("Tata Power")
	rule, err := rules.Create(ctx, b, model.RecurringTransaction{Name: "Electricity", AccountID: m.checking, PayeeID: &power, Amount: -1000,
		Frequency: model.RecurringFrequencyMonthly, IntervalCount: 1, NextDate: "2026-03-10", Mode: model.RecurringModeTrack, Autopay: true})
	require.NoError(t, err)
	due, err := rules.GetDue(ctx, "2026-04-15", &b, model.RecurringModeCreate)
	require.NoError(t, err)
	require.Empty(t, due, "a tracked rule never books a transaction")

	// Estimate, bill, reminder and payment are one bill.
	require.NoError(t, repo.AddOccurrence(ctx, *rule, "2026-03-10"))
	require.NoError(t, repo.AddOccurrence(ctx, *rule, "2026-03-10"))
	bills := list()
	require.Len(t, bills, 1)
	require.True(t, bills[0].Estimated)
	require.Equal(t, "unconfirmed", bills[0].Status)
	notice := model.BillNotice{Biller: "TATA POWER", Amount: 1840.5, DueDate: "2026-03-14"}
	require.NoError(t, repo.SaveNotice(ctx, b, notice))
	require.NoError(t, repo.SaveNotice(ctx, b, notice))
	bills = list()
	require.Len(t, bills, 1)
	require.False(t, bills[0].Estimated)
	require.Equal(t, 1840.5, bills[0].Amount)
	require.Equal(t, "2026-03-14", bills[0].DueDate)

	wrong := pay("2026-03-12", -900, power)
	bills = list()
	require.Equal(t, "unconfirmed", bills[0].Status, "a different amount isn't surely the payment")
	require.Equal(t, wrong, bills[0].Suggestion.ID)
	paid := pay("2026-03-13", -1840.5, power)
	bills = list()
	require.Equal(t, "paid", bills[0].Status)
	require.Equal(t, paid, bills[0].Payment.ID)
	// A replayed reminder doesn't open it again.
	require.NoError(t, repo.SaveNotice(ctx, b, model.BillNotice{Biller: "Tata Power", Amount: 2000, DueDate: "2026-03-16"}))
	bills = list()
	require.Len(t, bills, 1)
	require.Equal(t, "paid", bills[0].Status)
	require.Equal(t, 1840.5, bills[0].Amount)

	// The next estimate follows what was paid. A bill that came first is adopted.
	require.NoError(t, repo.SaveNotice(ctx, b, model.BillNotice{Biller: "Electricity", Amount: 1700, DueDate: "2026-04-12"}))
	require.NoError(t, repo.AddOccurrence(ctx, *rule, "2026-04-10"))
	require.NoError(t, repo.AddOccurrence(ctx, *rule, "2026-05-10"))
	bills = list()
	require.Len(t, bills, 3)
	require.Equal(t, 1700., bills[1].Amount)
	require.Equal(t, 1840.5, bills[2].Amount)
	require.Equal(t, "upcoming", bills[2].Status)

	// An unlinked payment isn't matched again, and a payment settles one bill.
	require.NoError(t, do(func(ctx context.Context, op model.AuditOperation) error {
		return repo.PayBill(ctx, op, bills[0].ID, nil)
	}))
	require.Equal(t, "unconfirmed", list()[0].Status)
	link := func(id, txn uuid.UUID) error {
		return do(func(ctx context.Context, op model.AuditOperation) error { return repo.PayBill(ctx, op, id, &txn) })
	}
	require.NoError(t, link(bills[0].ID, paid))
	require.ErrorIs(t, link(bills[1].ID, paid), repository.ErrAuditConflict)
	require.NoError(t, do(func(ctx context.Context, op model.AuditOperation) error {
		return repo.SaveBill(ctx, op, bills[2].ID, model.BillInput{Party: "Electricity", Amount: 1840.5, DueDate: "2026-05-10", Closed: "paid"}, false)
	}))
	bills = list()
	require.Equal(t, "paid", bills[2].Status)
	require.True(t, bills[2].Estimated)
	candidates, err := repo.BillCandidates(ctx, b, bills[0].ID)
	require.NoError(t, err)
	require.Equal(t, wrong, candidates[0].ID)

	// A deleted payment leaves the bill unconfirmed again.
	_, err = m.pool.Exec(ctx, `UPDATE transactions SET deleted=true WHERE id=$1`, paid)
	require.NoError(t, err)
	require.Equal(t, "unconfirmed", list()[0].Status)

	// Editing a rule from a client that doesn't know tracking keeps it tracked.
	rule.Mode, rule.Autopay = "", false
	require.NoError(t, rules.Update(ctx, b, rule.ID, *rule))
	again, err := rules.GetById(ctx, b, rule.ID)
	require.NoError(t, err)
	require.Equal(t, model.RecurringModeTrack, again.Mode)
	require.True(t, again.Autopay)
}

func TestRecurringSuggestions(t *testing.T) {
	ctx := context.Background()
	m := newMoneyBudget(t)
	repo := NewBillRepository(m.pool)
	add := func(name string, amounts map[string]float64) uuid.UUID {
		id := uuid.New()
		_, err := m.pool.Exec(ctx, `INSERT INTO payees(id,budget_id,name) VALUES($1,$2,$3)`, id, m.budgetID, name)
		require.NoError(t, err)
		for date, amount := range amounts {
			_, err := m.pool.Exec(ctx, `INSERT INTO transactions(id,budget_id,account_id,date,amount,status,payee_id) VALUES(gen_random_uuid(),$1,$2,$3,$4,'APPROVED',$5)`,
				m.budgetID, m.checking, date, amount, id)
			require.NoError(t, err)
		}
		return id
	}
	netflix := add("Netflix", map[string]float64{"2026-01-05": -649, "2026-02-05": -649, "2026-03-05": -649})
	add("Groceries", map[string]float64{"2026-02-25": -649, "2026-03-01": -649, "2026-03-05": -649})
	add("Stopped", map[string]float64{"2025-11-05": -649, "2025-12-05": -649, "2026-01-05": -649})
	add("Two so far", map[string]float64{"2026-02-05": -649, "2026-03-05": -649})
	got, err := repo.Suggestions(ctx, m.budgetID, "2026-03-20")
	require.NoError(t, err)
	require.Len(t, got, 1)
	require.Equal(t, netflix, got[0].PayeeID)
	require.Equal(t, -649., got[0].Amount)
	require.True(t, got[0].Fixed)
	require.Equal(t, "2026-04-05", got[0].NextDate)
	require.NoError(t, repo.DismissSuggestion(ctx, m.budgetID, netflix))
	got, err = repo.Suggestions(ctx, m.budgetID, "2026-03-20")
	require.NoError(t, err)
	require.Empty(t, got)
}
