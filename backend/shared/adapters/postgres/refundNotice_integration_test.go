package postgres

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestRefundNotices(t *testing.T) {
	ctx := context.Background()
	m := newMoneyBudget(t)
	b := m.budgetID
	repo := NewExpectedPaymentRepository(m.pool)
	exec := func(sql string, args ...any) {
		t.Helper()
		_, err := m.pool.Exec(ctx, sql, args...)
		require.NoError(t, err)
	}
	rail, wallet := uuid.New(), uuid.New()
	exec(`INSERT INTO payees(id,budget_id,name) VALUES($1,$3,'Railbook tickets'),($2,$3,'Quickpay')`, rail, wallet, b)
	pay := func(date string, amount float64, payee uuid.UUID) uuid.UUID {
		id := uuid.New()
		exec(`INSERT INTO transactions(id,budget_id,account_id,date,amount,status,payee_id) VALUES($1,$2,$3,$4,$5,'APPROVED',$6)`, id, b, m.checking, date, amount, payee)
		return id
	}
	booking := pay("2026-12-01", -2000, rail)
	named := pay("2026-12-02", -1900, wallet) // the bank names the shop, the payee doesn't
	exec(`INSERT INTO transaction_sources(budget_id,transaction_id,kind,raw_text,channel,merchant) VALUES($1,$2,'EMAIL','x','CARD','RAILBOOK')`, b, named)
	pay("2026-12-03", -1000, rail)   // too small
	pay("2026-12-03", -2000, wallet) // someone else
	pay("2026-01-03", -2000, rail)   // too old
	pay("2026-12-29", -2000, rail)   // after the message
	pay("2026-12-03", 2000, rail)    // money in

	read := model.RefundRead{Party: "Railbook", Amount: 1840.5, SourceKey: "email:gmail:1", ReceivedOn: "2026-12-27"}
	save := func(change func(*model.RefundRead)) {
		t.Helper()
		r := read
		change(&r)
		require.NoError(t, repo.SaveRefundNotice(ctx, b, r))
	}
	list := func() []model.RefundNotice {
		t.Helper()
		got, err := repo.RefundNotices(ctx, b)
		require.NoError(t, err)
		return got
	}
	do := func(fn func(context.Context, model.AuditOperation) error) error {
		op := model.AuditOperation{ID: uuid.New(), BudgetID: b, Kind: "TEST"}
		return NewAudit(m.pool).Do(ctx, op, func(ctx context.Context) error { return fn(ctx, op) })
	}
	accept := func(id uuid.UUID, purchase *uuid.UUID) (expected uuid.UUID, err error) {
		err = do(func(ctx context.Context, op model.AuditOperation) error {
			expected, err = repo.AcceptRefundNotice(ctx, op, id, purchase)
			return err
		})
		return expected, err
	}

	save(func(*model.RefundRead) {})
	save(func(*model.RefundRead) {}) // the job ran twice
	save(func(r *model.RefundRead) {
		r.Party, r.SourceKey, r.DueDate, r.Reference = "RailBook", "email:gmail:2", "2027-01-05", "4400112233"
	})
	got := list()
	require.Len(t, got, 1, "the same refund told twice is asked about once")
	require.Equal(t, "2027-01-05", *got[0].DueDate)
	require.Equal(t, "4400112233", got[0].Reference)
	ids := []uuid.UUID{}
	for _, p := range got[0].Purchases {
		ids = append(ids, p.ID)
	}
	require.Equal(t, []uuid.UUID{named, booking}, ids)
	open, err := repo.ExpectedPayments(ctx, b, nil, "2026-12-27")
	require.NoError(t, err)
	require.Empty(t, open, "nothing is expected until someone agrees")

	save(func(r *model.RefundRead) { r.SourceKey, r.Reference = "email:gmail:3", "5500112233" })
	require.Len(t, list(), 2, "another order's refund is another refund")
	require.NoError(t, repo.DismissRefundNotice(ctx, b, list()[0].ID))
	require.ErrorIs(t, repo.DismissRefundNotice(ctx, uuid.New(), list()[0].ID), repository.ErrNotFound)
	save(func(r *model.RefundRead) { r.SourceKey, r.Reference = "email:gmail:3", "5500112233" })
	require.Len(t, list(), 1, "a dismissed one stays away")

	notice := list()[0].ID
	small := pay("2026-12-04", -100, rail)
	_, err = accept(notice, &small)
	require.ErrorIs(t, err, repository.ErrNotFound, "a refund can't exceed the purchase")
	require.Len(t, list(), 1, "and it still waits")
	expected, err := accept(notice, &booking)
	require.NoError(t, err)
	_, err = accept(notice, &booking)
	require.ErrorIs(t, err, repository.ErrNotFound)
	open, err = repo.ExpectedPayments(ctx, b, nil, "2026-12-27")
	require.NoError(t, err)
	require.Len(t, open, 1)
	require.Equal(t, expected, open[0].ID)
	require.Equal(t, booking, open[0].Transaction.ID)
	require.Equal(t, "Ref 4400112233", open[0].Note)
	credit := pay("2026-12-30", 1840.5, rail)
	open, err = repo.ExpectedPayments(ctx, b, nil, "2026-12-31")
	require.NoError(t, err)
	require.Equal(t, credit, open[0].Suggestion.ID, "the bank's credit is found for it")

	// One the user already expects isn't asked about, and one with no purchase
	// on record can still be expected.
	exec(`INSERT INTO expected_payments(budget_id,kind,party,amount,created_at) VALUES($1,'refund','Shopkart',700,'2026-12-20')`, b)
	save(func(r *model.RefundRead) { r.Party, r.Amount, r.SourceKey = "Shopkart", 700, "email:gmail:4" })
	require.Empty(t, list())
	save(func(r *model.RefundRead) { r.Party, r.Amount, r.SourceKey = "Shopkart", 750, "email:gmail:5" })
	require.Empty(t, list()[0].Purchases)
	_, err = accept(list()[0].ID, nil)
	require.NoError(t, err)
	require.Empty(t, list())
}

func TestSoundsLike(t *testing.T) {
	m := newMoneyBudget(t)
	for _, tc := range []struct {
		a, b string
		want bool
	}{
		{"IRCTC E-Ticketing", "Indian Railway Catering & Tourism Corporation Ltd", true},
		{"BSNLMOBILE", "Bharat Sanchar Nigam", true},
		{"RAILBOOK", "Railbook tickets", true},
		{"Kartwala", "Foodly", false},
		{"Big Bazaar", "B B", false}, // two initials are too few
		{"Sample Foods", "Indian Railway Catering", false},
		{"Kartwala", "", false},
		{"a.b(c", "x [y* z)", false},
	} {
		for _, names := range [][2]string{{tc.a, tc.b}, {tc.b, tc.a}} {
			var got bool
			require.NoError(t, m.pool.QueryRow(context.Background(), `SELECT `+soundsLike("$1::text", "$2::text"), names[0], names[1]).Scan(&got))
			require.Equal(t, tc.want, got, "%q and %q", names[0], names[1])
		}
	}
}
