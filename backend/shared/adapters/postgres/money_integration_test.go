package postgres

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/rand"
	"sync"
	"testing"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

// moneyBudget is a budget set up like a real one: an inflow category the
// metadata names, two budget accounts and a tracking (loan) account.
type moneyBudget struct {
	budgetID, groupID, inflowID    uuid.UUID
	checking, savings, loan, payee uuid.UUID
	categories                     []uuid.UUID
	transfer                       map[uuid.UUID]uuid.UUID // account -> its transfer payee
	accountTypes                   map[uuid.UUID]string
	pool                           *pgxpool.Pool
	txns                           repository.TransactionRepository
	budgets                        repository.MonthlyBudgetRepository
	categoryRepo                   repository.CategoryRepository
}

func newMoneyBudget(t *testing.T) *moneyBudget {
	t.Helper()
	return seedMoneyBudget(t, testPool(t))
}

func seedMoneyBudget(t *testing.T, pool *pgxpool.Pool) *moneyBudget {
	t.Helper()
	m := &moneyBudget{
		budgetID: uuid.New(), groupID: uuid.New(), inflowID: uuid.New(),
		checking: uuid.New(), savings: uuid.New(), loan: uuid.New(), payee: uuid.New(),
		categories:   []uuid.UUID{uuid.New(), uuid.New(), uuid.New()},
		transfer:     map[uuid.UUID]uuid.UUID{},
		accountTypes: map[uuid.UUID]string{},
		pool:         pool,
		txns:         NewTransactionRepository(pool),
		budgets:      NewMonthlyBudgetRepository(pool),
		categoryRepo: NewCategoryRepository(pool),
	}
	mustExec(t, pool, `INSERT INTO budgets (id, name, metadata) VALUES ($1, 'Money', jsonb_build_object('inflowCategoryId', $2::text))`,
		m.budgetID, m.inflowID)
	mustExec(t, pool, `INSERT INTO category_groups (id, name, budget_id) VALUES ($1, 'Everyday', $2)`, m.groupID, m.budgetID)
	mustExec(t, pool, `INSERT INTO categories (id, name, budget_id, category_group_id, is_system) VALUES ($1, 'Inflow: Ready to Assign', $2, $3, TRUE)`,
		m.inflowID, m.budgetID, m.groupID)
	for i, id := range m.categories {
		mustExec(t, pool, `INSERT INTO categories (id, name, budget_id, category_group_id) VALUES ($1, $2, $3, $4)`,
			id, fmt.Sprintf("Category %d", i), m.budgetID, m.groupID)
	}
	mustExec(t, pool, `INSERT INTO payees (id, name, budget_id) VALUES ($1, 'Shop', $2)`, m.payee, m.budgetID)
	for id, typ := range map[uuid.UUID]string{m.checking: "checking", m.savings: "savings", m.loan: "loan"} {
		payee := uuid.New()
		mustExec(t, pool, `INSERT INTO accounts (id, name, budget_id, type) VALUES ($1, $2, $3, $4)`, id, typ, m.budgetID, typ)
		mustExec(t, pool, `INSERT INTO payees (id, name, budget_id, transfer_account_id) VALUES ($1, $2, $3, $4)`,
			payee, "Transfer : "+typ, m.budgetID, id)
		m.transfer[id] = payee
		m.accountTypes[id] = typ
	}
	return m
}

func (m *moneyBudget) txn(account uuid.UUID, category *uuid.UUID, date string, amount float64) model.Transaction {
	return model.Transaction{
		BudgetID: m.budgetID, AccountID: &account, PayeeID: &m.payee, CategoryID: category,
		Date: model.Date(date), Amount: amount, Status: model.TransactionStatusManual,
	}
}

func (m *moneyBudget) create(t *testing.T, txn model.Transaction) model.Transaction {
	t.Helper()
	created, err := m.txns.Create(context.Background(), txn)
	require.NoError(t, err)
	txn.ID = created[0].ID
	return txn
}

// transferPair writes both halves of a transfer, linked, the way the service
// does: the from side may carry a category.
func (m *moneyBudget) transferPair(t *testing.T, from, to uuid.UUID, category *uuid.UUID, date string, amount float64) (model.Transaction, model.Transaction) {
	t.Helper()
	ctx := context.Background()
	a := m.txn(from, category, date, amount)
	a.PayeeID = ptr(m.transfer[to])
	a = m.create(t, a)
	b := m.txn(to, nil, date, -amount)
	b.PayeeID = ptr(m.transfer[from])
	b.TransferAccountID, b.TransferTransactionID = &from, &a.ID
	b = m.create(t, b)
	a.TransferAccountID, a.TransferTransactionID = &to, &b.ID
	require.NoError(t, m.txns.Update(ctx, m.budgetID, a.ID, a))
	return a, b
}

func ptr[T any](v T) *T { return &v }

func near(a, b float64) bool { return math.Abs(a-b) < 0.005 }

// checkIdentities checks, straight from the tables, the two rules every
// screen relies on:
//
//  1. A category's balance is everything assigned to it plus everything spent
//     from it (live, non-rejected, on budget accounts), up to that month.
//  2. For every month, the balances of all categories, Ready to Assign
//     included, add up to the total of the budget accounts.
func (m *moneyBudget) checkIdentities(t *testing.T, step string) {
	t.Helper()
	ctx := context.Background()

	rows, err := m.pool.Query(ctx, `
		SELECT v.month, v.category_id, v.available_balance::float8,
		  -- rule 1, computed without the view
		  COALESCE((SELECT SUM(mb.budgeted) FROM monthly_budgets mb
		            WHERE mb.budget_id = v.budget_id AND mb.category_id = v.category_id AND mb.month <= v.month), 0)::float8
		  + COALESCE((SELECT SUM(t.amount) FROM transactions t JOIN accounts a ON a.id = t.account_id
		              WHERE t.budget_id = v.budget_id AND t.category_id = v.category_id AND t.deleted = FALSE
		                AND t.status <> 'REJECTED' AND a.type IN ('checking', 'savings', 'creditCard')
		                AND to_char(t.date::date, 'YYYY-MM') <= v.month), 0)::float8
		FROM category_balances_by_month v
		WHERE v.budget_id = $1 AND v.category_id <> $2`, m.budgetID, m.inflowID)
	require.NoError(t, err)
	for rows.Next() {
		var month string
		var category uuid.UUID
		var got, want float64
		require.NoError(t, rows.Scan(&month, &category, &got, &want))
		require.Truef(t, near(got, want), "%s: category %s in %s: balance %.2f, want %.2f", step, category, month, got, want)
	}
	require.NoError(t, rows.Err())

	rows, err = m.pool.Query(ctx, `
		SELECT v.month, SUM(v.available_balance)::float8,
		  COALESCE((SELECT SUM(t.amount) FROM transactions t JOIN accounts a ON a.id = t.account_id
		            WHERE t.budget_id = $1 AND t.deleted = FALSE AND t.status <> 'REJECTED'
		              AND a.type IN ('checking', 'savings', 'creditCard') AND a.deleted = FALSE
		              AND to_char(t.date::date, 'YYYY-MM') <= v.month), 0)::float8
		FROM category_balances_by_month v
		WHERE v.budget_id = $1
		GROUP BY v.month`, m.budgetID)
	require.NoError(t, err)
	for rows.Next() {
		var month string
		var balances, accounts float64
		require.NoError(t, rows.Scan(&month, &balances, &accounts))
		require.Truef(t, near(balances, accounts), "%s: in %s categories hold %.2f but budget accounts hold %.2f", step, month, balances, accounts)
	}
	require.NoError(t, rows.Err())

	// Ready to Assign (the endpoint) is the inflow row's latest balance.
	rta, err := m.categoryRepo.GetInflowBalance(ctx, m.budgetID)
	require.NoError(t, err)
	var inflowLatest float64
	err = m.pool.QueryRow(ctx, `
		SELECT COALESCE((SELECT available_balance FROM category_balances_by_month
		                 WHERE budget_id = $1 AND category_id = $2 ORDER BY month DESC LIMIT 1), 0)::float8`,
		m.budgetID, m.inflowID).Scan(&inflowLatest)
	require.NoError(t, err)
	require.Truef(t, near(rta, inflowLatest), "%s: Ready to Assign %.2f, inflow row %.2f", step, rta, inflowLatest)
}

// The cases the old stored balance got wrong (C1, C2, C5, C6).
func TestMoney_TransfersTrackingAccountsAndRejected(t *testing.T) {
	m := newMoneyBudget(t)
	ctx := context.Background()
	car := m.categories[0]

	m.create(t, m.txn(m.checking, &m.inflowID, "2026-10-01", 5000))
	require.NoError(t, m.budgets.SetBudgeted(ctx, m.budgetID, car, "2026-10", 600))
	m.checkIdentities(t, "income and budget")

	// C5: a categorized payment to a tracking account counts as activity.
	pay, loanSide := m.transferPair(t, m.checking, m.loan, &car, "2026-10-05", -500)
	m.checkIdentities(t, "loan payment")
	var activity, available float64
	require.NoError(t, m.pool.QueryRow(ctx, `SELECT monthly_activity::float8, available_balance::float8
		FROM category_balances_by_month WHERE budget_id = $1 AND category_id = $2 AND month = '2026-10'`,
		m.budgetID, car).Scan(&activity, &available))
	require.Equal(t, -500.0, activity)
	require.Equal(t, 100.0, available)

	// C1: deleting both halves (from the tracking side) gives the money back.
	require.NoError(t, m.txns.DeleteById(ctx, m.budgetID, loanSide.ID))
	require.NoError(t, m.txns.DeleteById(ctx, m.budgetID, pay.ID))
	m.checkIdentities(t, "transfer deleted")

	// C6: uncategorized spending on a budget account comes out of Ready to Assign.
	before, err := m.categoryRepo.GetInflowBalance(ctx, m.budgetID)
	require.NoError(t, err)
	m.create(t, m.txn(m.checking, nil, "2026-10-07", -40))
	after, err := m.categoryRepo.GetInflowBalance(ctx, m.budgetID)
	require.NoError(t, err)
	require.InDelta(t, before-40, after, 0.001)

	// C6: a loan disbursement into checking lands in Ready to Assign.
	m.transferPair(t, m.checking, m.loan, nil, "2026-10-08", 10000)
	rta, err := m.categoryRepo.GetInflowBalance(ctx, m.budgetID)
	require.NoError(t, err)
	require.InDelta(t, after+10000, rta, 0.001)
	m.checkIdentities(t, "disbursement")

	// C6: a category on a tracking account moves nothing.
	m.create(t, m.txn(m.loan, &car, "2026-10-09", -60))
	m.checkIdentities(t, "category on loan account")

	// R7: a rejected transaction isn't money.
	rejected := m.create(t, m.txn(m.checking, &car, "2026-10-10", -999))
	moved, err := m.txns.TransitionStatus(ctx, m.budgetID, rejected.ID, model.TransactionStatusManual, model.TransactionStatusRejected)
	require.NoError(t, err)
	require.True(t, moved)
	m.checkIdentities(t, "rejected")

	// R4: a deleted category's money goes back to Ready to Assign.
	require.NoError(t, m.categoryRepo.DeleteById(ctx, m.budgetID, car))
	m.checkIdentities(t, "category deleted")

	// C7: Ready to Assign itself can't be deleted.
	require.ErrorIs(t, m.categoryRepo.DeleteById(ctx, m.budgetID, m.inflowID), repository.ErrInUse)
}

// A random run of creates, edits, deletes, transfers and budgeting, checking
// the identities after every step.
func TestMoney_IdentitiesHoldThroughRandomEdits(t *testing.T) {
	m := newMoneyBudget(t)
	ctx := context.Background()
	rng := rand.New(rand.NewSource(20261214))
	accounts := []uuid.UUID{m.checking, m.savings, m.loan}
	months := []string{"2026-09", "2026-10", "2026-11", "2026-12", "2027-01"}
	date := func() string { return fmt.Sprintf("%s-%02d", months[rng.Intn(len(months))], 1+rng.Intn(28)) }
	category := func(account uuid.UUID) *uuid.UUID {
		if m.accountTypes[account] == "loan" || rng.Intn(5) == 0 {
			return nil
		}
		if rng.Intn(4) == 0 {
			return &m.inflowID
		}
		return &m.categories[rng.Intn(len(m.categories))]
	}
	amount := func() float64 { return float64(rng.Intn(200000)-120000) / 100 }

	var live []model.Transaction
	for step := 0; step < 150; step++ {
		var label string
		switch op := rng.Intn(7); {
		case op <= 1 || len(live) == 0:
			acc := accounts[rng.Intn(len(accounts))]
			live = append(live, m.create(t, m.txn(acc, category(acc), date(), amount())))
			label = "create"
		case op == 2:
			i := rng.Intn(len(live))
			txn := live[i]
			if txn.TransferTransactionID == nil {
				txn.Amount = amount()
				txn.Date = model.Date(date())
				txn.CategoryID = category(*txn.AccountID)
			} else {
				txn.Note = "edited"
			}
			require.NoError(t, m.txns.Update(ctx, m.budgetID, txn.ID, txn))
			live[i] = txn
			label = "edit"
		case op == 3:
			i := rng.Intn(len(live))
			txn := live[i]
			require.NoError(t, m.txns.DeleteById(ctx, m.budgetID, txn.ID))
			live = append(live[:i], live[i+1:]...)
			if txn.TransferTransactionID != nil {
				err := m.txns.DeleteById(ctx, m.budgetID, *txn.TransferTransactionID)
				if !errors.Is(err, repository.ErrNotFound) {
					require.NoError(t, err)
				}
				for j := range live {
					if live[j].ID == *txn.TransferTransactionID {
						live = append(live[:j], live[j+1:]...)
						break
					}
				}
			}
			label = "delete"
		case op == 4:
			from, to := accounts[rng.Intn(2)], accounts[rng.Intn(3)]
			if from == to {
				to = m.loan
			}
			var cat *uuid.UUID
			if m.accountTypes[to] == "loan" {
				cat = &m.categories[rng.Intn(len(m.categories))]
			}
			a, b := m.transferPair(t, from, to, cat, date(), amount())
			live = append(live, a, b)
			label = "transfer"
		case op == 5:
			require.NoError(t, m.budgets.SetBudgeted(ctx, m.budgetID,
				m.categories[rng.Intn(len(m.categories))], months[rng.Intn(len(months))], float64(rng.Intn(100000))/100))
			label = "budget"
		default:
			i := rng.Intn(len(live))
			if live[i].Status == model.TransactionStatusManual {
				moved, err := m.txns.TransitionStatus(ctx, m.budgetID, live[i].ID,
					model.TransactionStatusManual, model.TransactionStatusRejected)
				require.NoError(t, err)
				if moved {
					live[i].Status = model.TransactionStatusRejected
				}
			}
			label = "reject"
		}
		m.checkIdentities(t, fmt.Sprintf("step %d (%s)", step, label))
	}
}

// C3: two deletes of one transaction at once. Exactly one wins; the other
// finds it gone instead of deleting it a second time.
func TestMoney_ConcurrentDeletesDeleteOnce(t *testing.T) {
	m := newMoneyBudget(t)
	ctx := context.Background()
	txn := m.create(t, m.txn(m.checking, &m.categories[0], "2026-10-02", -80))
	dbTxn := NewDBTxn(m.pool)

	var wg sync.WaitGroup
	results := make([]error, 2)
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i] = dbTxn.Do(ctx, func(ctx context.Context) error {
				if _, err := m.txns.LockVersion(ctx, m.budgetID, txn.ID); err != nil {
					return err
				}
				time.Sleep(20 * time.Millisecond)
				return m.txns.DeleteById(ctx, m.budgetID, txn.ID)
			})
		}(i)
	}
	wg.Wait()
	ok, gone := 0, 0
	for _, err := range results {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, repository.ErrNotFound):
			gone++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	require.Equal(t, [2]int{1, 1}, [2]int{ok, gone})
}

// Locking either half of a transfer locks both, lowest id first, so edits
// from the two sides queue up instead of deadlocking.
func TestMoney_TransferHalvesLockTogetherWithoutDeadlock(t *testing.T) {
	m := newMoneyBudget(t)
	ctx := context.Background()
	a, b := m.transferPair(t, m.checking, m.loan, nil, "2026-10-03", -300)
	dbTxn := NewDBTxn(m.pool)

	var wg sync.WaitGroup
	errs := make(chan error, 40)
	for _, id := range []uuid.UUID{a.ID, b.ID} {
		for i := 0; i < 20; i++ {
			wg.Add(1)
			go func(id uuid.UUID) {
				defer wg.Done()
				errs <- dbTxn.Do(ctx, func(ctx context.Context) error {
					if _, err := m.txns.LockVersion(ctx, m.budgetID, id); err != nil {
						return err
					}
					time.Sleep(2 * time.Millisecond)
					return nil
				})
			}(id)
		}
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}

	// Holding one half's lock blocks the other half.
	tx, err := m.pool.Begin(ctx)
	require.NoError(t, err)
	defer tx.Rollback(ctx)
	_, err = m.txns.LockVersion(contextWithTx(ctx, tx), m.budgetID, a.ID)
	require.NoError(t, err)
	var locked bool
	require.NoError(t, m.pool.QueryRow(ctx, `
		SELECT NOT EXISTS (SELECT 1 FROM transactions WHERE id = $1 FOR UPDATE SKIP LOCKED)`, b.ID).Scan(&locked))
	require.True(t, locked, "the other half is locked too")
}

// Category group totals are sums of their categories for every month.
func TestMoney_GroupTotalsSumTheirCategories(t *testing.T) {
	m := newMoneyBudget(t)
	ctx := context.Background()
	require.NoError(t, m.budgets.SetBudgeted(ctx, m.budgetID, m.categories[0], "2026-09", 300))
	require.NoError(t, m.budgets.SetBudgeted(ctx, m.budgetID, m.categories[1], "2026-11", 200))
	m.create(t, m.txn(m.checking, &m.categories[0], "2026-10-04", -120))
	mustExec(t, m.pool, `UPDATE categories SET hidden = TRUE WHERE id = $1`, m.categories[2])
	require.NoError(t, m.budgets.SetBudgeted(ctx, m.budgetID, m.categories[2], "2026-10", 50))

	groups, err := NewCategoryGroupRepository(m.pool).GetAll(ctx, m.budgetID)
	require.NoError(t, err)
	var everyday, hidden *model.CategoryGroup
	for i := range groups {
		switch groups[i].ID {
		case m.groupID:
			everyday = &groups[i]
		case uuid.Nil:
			hidden = &groups[i]
		}
	}
	require.NotNil(t, everyday)
	require.NotNil(t, hidden)
	require.Len(t, everyday.Categories, 2, "the inflow and hidden categories aren't listed in the group")
	// Category 0 has 300 from September on and spends 120 in October;
	// category 1 starts in November with 200.
	require.Equal(t, 300.0, everyday.Balance["2026-09"])
	require.Equal(t, 180.0, everyday.Balance["2026-10"])
	require.Equal(t, 380.0, everyday.Balance["2026-11"])
	require.Equal(t, -120.0, everyday.Activity["2026-10"])
	require.Len(t, hidden.Categories, 1)
	require.Equal(t, 50.0, hidden.Balance["2026-10"])
}

// C8, C10, C11 at the table: a rule only takes its own budget's rows, keeps
// the day it was set for, and moves on only from where it is.
func TestMoney_RecurringRules(t *testing.T) {
	m := newMoneyBudget(t)
	ctx := context.Background()
	repo := NewRecurringTransactionRepository(m.pool)
	rule := model.RecurringTransaction{
		Name: "Rent", AccountID: m.checking, PayeeID: &m.payee, CategoryID: &m.categories[0],
		Amount: -1000, Frequency: model.RecurringFrequencyMonthly, IntervalCount: 1, NextDate: "2027-01-31",
	}

	onLoan := rule
	onLoan.AccountID = m.loan
	_, err := repo.Create(ctx, m.budgetID, onLoan)
	require.ErrorIs(t, err, repository.ErrNotFound, "no category on a tracking account")

	foreign := rule
	other := newMoneyBudget(t)
	foreign.CategoryID = &other.categories[0]
	_, err = repo.Create(ctx, m.budgetID, foreign)
	require.ErrorIs(t, err, repository.ErrNotFound, "no category from another budget")

	created, err := repo.Create(ctx, m.budgetID, rule)
	require.NoError(t, err)
	require.Equal(t, 31, created.AnchorDay)

	stale := *created
	created.Amount = -1111
	require.NoError(t, repo.Update(ctx, m.budgetID, created.ID, *created))
	moved, err := repo.MarkRun(ctx, stale, "2027-02-28")
	require.NoError(t, err)
	require.False(t, moved, "a same-date edit invalidates the old booking")
	moved, err = repo.MarkRun(ctx, *created, "2027-02-28")
	require.NoError(t, err)
	require.True(t, moved)
	moved, err = repo.MarkRun(ctx, *created, "2027-02-28")
	require.NoError(t, err)
	require.False(t, moved, "a second run at the same occurrence does nothing")

	got, err := repo.GetById(ctx, m.budgetID, created.ID)
	require.NoError(t, err)
	require.Equal(t, model.Date("2027-02-28"), got.NextDate)
	require.Equal(t, 31, got.AnchorDay, "moving on keeps the anchor")

	require.ErrorIs(t, repo.Update(ctx, m.budgetID, created.ID, *created), repository.ErrNotFound, "stale edit cannot reopen a booked date")
	got.NextDate = "2027-03-15"
	require.NoError(t, repo.Update(ctx, m.budgetID, created.ID, *got))
	got, err = repo.GetById(ctx, m.budgetID, created.ID)
	require.NoError(t, err)
	require.Equal(t, 15, got.AnchorDay, "a date set by a person re-anchors the rule")
}

func TestSpendingWithoutCardGroup(t *testing.T) {
	m := newMoneyBudget(t)
	for _, acc := range []uuid.UUID{m.checking, m.loan} {
		mustCreate(t, m.txns, m.txn(acc, &m.categories[0], "2026-04-15", -25))
	}
	rows, err := NewReportRepository(m.pool).GetExpenseRows(context.Background(), model.ReportParams{
		BudgetID: m.budgetID, Start: "2026-04-01", End: "2026-05-01",
	})
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, -25.0, rows[0].Net)
}

func TestReportScopesAgreeOnBudgetAndTrackingAccounts(t *testing.T) {
	m := newMoneyBudget(t)
	ctx := context.Background()
	r := NewReportRepository(m.pool)
	const start = "2026-04-01"
	const end = "2026-05-01"
	for _, acc := range []uuid.UUID{m.checking, m.loan} {
		mustCreate(t, m.txns, m.txn(acc, &m.inflowID, start, 100))
		mustCreate(t, m.txns, m.txn(acc, &m.categories[0], start, -25))
	}
	income, err := r.GetIncomeRows(ctx, model.ReportParams{BudgetID: m.budgetID, Start: start, End: end})
	require.NoError(t, err)
	require.Len(t, income, 1)
	require.Equal(t, 100.0, income[0].Amount)
	expenses, err := r.GetExpenseRows(ctx, model.ReportParams{BudgetID: m.budgetID, Start: start, End: end})
	require.NoError(t, err)
	require.Len(t, expenses, 1)
	cash, err := r.GetIncomeRows(ctx, model.ReportParams{BudgetID: m.budgetID, Start: start, End: end})
	require.NoError(t, err)
	require.Len(t, cash, 1)
	spending, err := r.GetCashFlowSpendingRows(ctx, model.ReportParams{BudgetID: m.budgetID, Start: start, End: end})
	require.NoError(t, err)
	require.Len(t, spending, 1)
	_, err = r.GetTransferFlowRows(ctx, model.ReportParams{BudgetID: m.budgetID, Start: start, End: end})
	require.NoError(t, err)
	_, err = r.GetNetWorthByMonth(ctx, model.ReportParams{BudgetID: m.budgetID, Start: start, End: end})
	require.NoError(t, err)
	_, err = r.GetLoanBalanceInputs(ctx, model.ReportParams{BudgetID: m.budgetID, End: end})
	require.NoError(t, err)
}

// audited runs work as one audited operation on the budget.
func (m *moneyBudget) audited(work func(context.Context, model.AuditOperation) error) error {
	op := model.AuditOperation{ID: uuid.New(), BudgetID: m.budgetID, Kind: "TEST"}
	return NewAudit(m.pool).Do(context.Background(), op, func(ctx context.Context) error { return work(ctx, op) })
}
