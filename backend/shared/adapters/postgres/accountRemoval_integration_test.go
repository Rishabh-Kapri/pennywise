package postgres

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestAccountRemoval(t *testing.T) {
	ctx := context.Background()
	m := newMoneyBudget(t)
	b := m.budgetID
	repo := NewAccountRemoval(m.pool)
	exec := func(sql string, args ...any) {
		t.Helper()
		_, err := m.pool.Exec(ctx, sql, args...)
		require.NoError(t, err)
	}
	remove := func(budget, account uuid.UUID) error {
		op := model.AuditOperation{ID: uuid.New(), BudgetID: budget, Kind: "DELETE_ACCOUNT"}
		return NewAudit(m.pool).Do(ctx, op, func(ctx context.Context) error { return repo.Delete(ctx, op, account) })
	}
	counts := func(account uuid.UUID) map[string]int {
		t.Helper()
		u, err := repo.Usage(ctx, b, account)
		require.NoError(t, err)
		got := map[string]int{}
		for _, use := range u.InUse {
			got[use.Kind] = use.Count
			require.Len(t, use.Items, min(use.Count, 5))
		}
		require.Equal(t, len(got) == 0, u.CanDelete)
		return got
	}

	// Both sides of a transfer are one use, whichever account it's seen from.
	m.transferPair(t, m.checking, m.savings, nil, "2026-02-01", -300)
	require.Equal(t, map[string]int{"transactions": 1}, counts(m.savings))
	require.ErrorIs(t, remove(b, m.savings), repository.ErrInUse)

	// With this side gone, the other account's half still blocks it.
	exec(`UPDATE transactions SET deleted=TRUE WHERE account_id=$1`, m.savings)
	require.Equal(t, map[string]int{"transfers": 1}, counts(m.savings))
	require.ErrorIs(t, remove(b, m.savings), repository.ErrInUse)
	exec(`UPDATE transactions SET deleted=TRUE WHERE budget_id=$1`, b)

	exec(`INSERT INTO recurring_transactions(budget_id,name,account_id,payee_id,amount,frequency,next_date,anchor_day,paused)
 VALUES($1,'Save',$2,$3,-10,'monthly','2026-03-01',1,TRUE)`, b, m.checking, m.transfer[m.savings])
	exec(`INSERT INTO statement_imports(budget_id,file_name,file_hash,status,sections)
 VALUES($1,'private.pdf','x','ready',jsonb_build_array(jsonb_build_object('accountId',$2::text)))`, b, m.savings)
	require.Equal(t, map[string]int{"recurring": 1, "statements": 1}, counts(m.savings))
	u, err := repo.Usage(ctx, b, m.savings)
	require.NoError(t, err)
	for _, use := range u.InUse {
		require.NotContains(t, use.Items[0].Label, "private")
	}
	require.ErrorIs(t, remove(b, m.savings), repository.ErrInUse)
	exec(`UPDATE recurring_transactions SET deleted=TRUE WHERE budget_id=$1`, b)
	exec(`UPDATE statement_imports SET deleted=TRUE WHERE budget_id=$1`, b)

	// Only its own budget can see or delete it.
	_, err = repo.Usage(ctx, uuid.New(), m.savings)
	require.ErrorIs(t, err, repository.ErrNotFound)
	other := seedMoneyBudget(t, m.pool)
	require.ErrorIs(t, remove(other.budgetID, m.savings), repository.ErrNotFound)

	exec(`INSERT INTO payee_rules(budget_id,payee_id,match_string) VALUES($1,$2,'SAVE')`, b, m.transfer[m.savings])
	u, err = repo.Usage(ctx, b, m.savings)
	require.NoError(t, err)
	require.True(t, u.CanDelete)
	require.Equal(t, 1, u.Removes.PayeeRules)
	require.NoError(t, remove(b, m.savings))
	require.ErrorIs(t, remove(b, m.savings), repository.ErrNotFound)

	var gone, kept, audited bool
	require.NoError(t, m.pool.QueryRow(ctx, `SELECT
 (SELECT bool_and(deleted) FROM payees WHERE transfer_account_id=$1) AND (SELECT bool_and(deleted) FROM payee_rules WHERE budget_id=$2),
 EXISTS(SELECT FROM transactions WHERE account_id=$1),
 EXISTS(SELECT FROM audit_history WHERE budget_id=$2 AND entity_type='accounts' AND entity_id=$1 AND action='DELETE')`,
		m.savings, b).Scan(&gone, &kept, &audited))
	require.True(t, gone)
	require.True(t, kept, "deleted transactions stay for history")
	require.True(t, audited)
	history, err := NewAudit(m.pool).History(ctx, b, nil)
	require.NoError(t, err)
	require.Equal(t, "DELETE_ACCOUNT", history[0].Kind)
	accounts, err := NewAccountRepository(m.pool).GetAll(ctx, b)
	require.NoError(t, err)
	for _, a := range accounts {
		require.NotEqual(t, m.savings, a.ID)
	}

	// A loan's own details don't block it; sharing an EMI does.
	topUp := uuid.New()
	exec(`INSERT INTO accounts(id,budget_id,name,type) VALUES($1,$2,'Top up','loan')`, topUp, b)
	exec(`INSERT INTO loan_metadata(account_id,interest_rate,original_balance,monthly_payment,loan_start_date)
 VALUES ($1,7.2,5000,300,'2026-01-01'),($2,8,2000,100,'2026-01-01')`, m.loan, topUp)
	u, err = repo.Usage(ctx, b, topUp)
	require.NoError(t, err)
	require.True(t, u.CanDelete)
	require.True(t, u.Removes.LoanDetails)
	op := model.AuditOperation{ID: uuid.New(), BudgetID: b, Kind: "LINK_LOANS"}
	require.NoError(t, NewAudit(m.pool).Do(ctx, op, func(ctx context.Context) error {
		return second(NewLoanLinks(m.pool).SaveSplit(ctx, op, model.LoanSplit{SourceID: m.loan, Kind: "link", EffectiveOn: "2026-02-01",
			Parts: []model.LoanPart{{AccountID: m.loan, Amount: 300, Rate: 7.2}, {AccountID: topUp, Amount: 100, Rate: 8}}}))
	}))
	require.Equal(t, map[string]int{"linkedLoans": 1}, counts(topUp))
	require.Equal(t, map[string]int{"linkedLoans": 1}, counts(m.loan))
	require.ErrorIs(t, remove(b, topUp), repository.ErrInUse)

	// Once the link ends, the shared months still block it.
	op = model.AuditOperation{ID: uuid.New(), BudgetID: b, Kind: "UNLINK_LOANS"}
	var revision int64
	require.NoError(t, m.pool.QueryRow(ctx, `SELECT max(revision) FROM loan_splits WHERE budget_id=$1`, b).Scan(&revision))
	require.NoError(t, NewAudit(m.pool).Do(ctx, op, func(ctx context.Context) error {
		return second(NewLoanLinks(m.pool).SaveSplit(ctx, op, model.LoanSplit{SourceID: m.loan, Kind: "unlink", EffectiveOn: "2026-05-01", Revision: revision,
			Parts: []model.LoanPart{{AccountID: m.loan, Amount: 300, Rate: 7.2}, {AccountID: topUp, Amount: 100, Rate: 8}}}))
	}))
	require.Equal(t, map[string]int{"linkedLoans": 1}, counts(topUp))

	// A goal to pay a loan off blocks it; a bill it would have paid doesn't.
	car := uuid.New()
	exec(`INSERT INTO accounts(id,budget_id,name,type) VALUES($1,$2,'Car','loan')`, car, b)
	exec(`INSERT INTO plan_goals(budget_id,name,kind,deadline,loan_id,start_month) VALUES($1,'Clear the car','loan','2030-01',$2,'2026-01')`, b, car)
	exec(`INSERT INTO bills(budget_id,party,billed,due_date,period,account_id) VALUES($1,'Power',500,'2026-03-01','2026-03-01',$2)`, b, car)
	require.Equal(t, map[string]int{"goals": 1}, counts(car))
	require.ErrorIs(t, remove(b, car), repository.ErrInUse)
	exec(`DELETE FROM plan_goals WHERE budget_id=$1`, b)
	require.NoError(t, remove(b, car))
	var unnamed bool
	require.NoError(t, m.pool.QueryRow(ctx, `SELECT account_id IS NULL FROM bills WHERE budget_id=$1`, b).Scan(&unnamed))
	require.True(t, unnamed)

	gold := uuid.New()
	exec(`INSERT INTO accounts(id,budget_id,name,type) VALUES($1,$2,'Gold','asset')`, gold, b)
	exec(`INSERT INTO asset_valuations(account_id,budget_id,as_of,value) VALUES($1,$2,'2026-02-01',900)`, gold, b)
	u, err = repo.Usage(ctx, b, gold)
	require.NoError(t, err)
	require.True(t, u.CanDelete)
	require.Equal(t, 1, u.Removes.AssetValues)
}
