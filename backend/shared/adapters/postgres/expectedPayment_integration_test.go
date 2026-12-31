package postgres

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestExpectedPayments(t *testing.T) {
	ctx := context.Background()
	m := newMoneyBudget(t)
	b := m.budgetID
	repo := NewExpectedPaymentRepository(m.pool)
	do := func(fn func(context.Context, model.AuditOperation) error) error {
		op := model.AuditOperation{ID: uuid.New(), BudgetID: b, Kind: "TEST"}
		return NewAudit(m.pool).Do(ctx, op, func(ctx context.Context) error { return fn(ctx, op) })
	}
	shop, other, food := uuid.New(), uuid.New(), uuid.New()
	mustExec(t, m.pool, `INSERT INTO payees(id,budget_id,name) VALUES($1,$3,'Amazon'),($2,$3,'Someone else')`, shop, other, b)
	mustExec(t, m.pool, `INSERT INTO categories(id,budget_id,name,category_group_id) SELECT $1,$2,'Shopping',category_group_id FROM categories WHERE budget_id=$2 AND category_group_id IS NOT NULL LIMIT 1`, food, b)
	add := func(date string, amount float64, payee uuid.UUID, category *uuid.UUID) uuid.UUID {
		id := uuid.New()
		_, err := m.pool.Exec(ctx, `INSERT INTO transactions(id,budget_id,account_id,date,amount,status,payee_id,category_id) VALUES($1,$2,$3,$4,$5,'APPROVED',$6,$7)`,
			id, b, m.checking, date, amount, payee, category)
		require.NoError(t, err)
		return id
	}
	create := func(in model.ExpectedPaymentInput) (uuid.UUID, error) {
		id := uuid.New()
		return id, do(func(ctx context.Context, op model.AuditOperation) error {
			return repo.SaveExpected(ctx, op, id, in, true)
		})
	}
	match := func(id, txn uuid.UUID, useCategory bool) error {
		return do(func(ctx context.Context, op model.AuditOperation) error {
			return repo.MatchExpected(ctx, op, id, txn, useCategory, nil)
		})
	}
	get := func(txn uuid.UUID) model.ExpectedPayment {
		t.Helper()
		list, err := repo.ExpectedPayments(ctx, b, &txn, "2026-03-20")
		require.NoError(t, err)
		require.Len(t, list, 1)
		return list[0]
	}
	purchase := add("2026-03-01", -1000, shop, &food)
	early := add("2026-02-01", 600, shop, nil)
	refund := model.ExpectedPaymentInput{Kind: "refund", Party: "Amazon", Amount: 1000.01, TransactionID: &purchase}
	_, err := create(refund)
	require.ErrorIs(t, err, repository.ErrNotFound, "a refund can't exceed the purchase")
	due := "2026-03-15"
	refund.Amount, refund.DueDate = 600, &due
	id, err := create(refund)
	require.NoError(t, err)
	require.Equal(t, "overdue", get(purchase).Status)
	require.Nil(t, get(purchase).Suggestion, "a credit from before the purchase isn't its refund")

	first := add("2026-03-05", 400, shop, nil)
	second := add("2026-03-09", 200, shop, nil)
	stranger := add("2026-03-10", 600, other, nil)
	list, err := repo.ExpectedCandidates(ctx, b, id)
	require.NoError(t, err)
	order := []uuid.UUID{}
	for _, c := range list {
		order = append(order, c.ID)
	}
	require.Equal(t, []uuid.UUID{stranger, second, first}, order)
	require.Equal(t, "payer", get(purchase).Why, "part of it from the shop beats the amount from a stranger")
	require.Equal(t, first, get(purchase).Suggestion.ID)
	refuse := func(txn uuid.UUID) {
		t.Helper()
		require.NoError(t, do(func(ctx context.Context, op model.AuditOperation) error { return repo.RefuseExpected(ctx, op, id, txn) }))
	}
	refuse(first)
	refuse(first)
	require.Equal(t, "amount", get(purchase).Why, "200 of 600 is too little to be it")
	require.Equal(t, stranger, get(purchase).Suggestion.ID)
	refuse(stranger)
	require.Nil(t, get(purchase).Suggestion)
	list, err = repo.ExpectedCandidates(ctx, b, id)
	require.NoError(t, err)
	require.Len(t, list, 3, "a refused credit can still be picked by hand")

	require.NoError(t, match(id, first, true))
	require.Equal(t, 400., get(purchase).Received)
	require.Equal(t, second, get(purchase).Suggestion.ID, "the rest is suggested")
	require.Equal(t, "both", get(purchase).Why)
	var category uuid.UUID
	var version int
	require.NoError(t, m.pool.QueryRow(ctx, `SELECT category_id,version FROM transactions WHERE id=$1`, first).Scan(&category, &version))
	require.Equal(t, food, category)
	require.Equal(t, 2, version)
	undo := func(txn uuid.UUID) {
		t.Helper()
		require.NoError(t, do(func(ctx context.Context, op model.AuditOperation) error { return repo.UndoExpected(ctx, op, id, txn) }))
	}
	categoryOf := func(txn uuid.UUID) (category *uuid.UUID) {
		t.Helper()
		require.NoError(t, m.pool.QueryRow(ctx, `SELECT category_id FROM transactions WHERE id=$1`, txn).Scan(&category))
		return category
	}
	undo(first)
	require.Zero(t, get(purchase).Received)
	require.Nil(t, categoryOf(first), "undo gives the credit its own category back")
	require.Equal(t, first, get(purchase).Suggestion.ID, "an undone match is asked about again")
	refuse(first)
	undo(first)
	require.Equal(t, first, get(purchase).Suggestion.ID, "so is an undone refusal")
	require.NoError(t, match(id, first, true))
	mustExec(t, m.pool, `UPDATE transactions SET note='mine',version=version+1 WHERE id=$1`, first)
	undo(first)
	require.Equal(t, food, *categoryOf(first), "a credit changed since keeps its category")
	require.NoError(t, match(id, first, true))
	require.NoError(t, match(id, second, false))
	require.Equal(t, "received", get(second).Status)

	lent, err := create(model.ExpectedPaymentInput{Kind: "lent", Party: "Asha", Amount: 600})
	require.NoError(t, err)
	require.ErrorIs(t, match(lent, first, false), repository.ErrAuditConflict, "a credit counts once")
	require.ErrorIs(t, match(lent, purchase, false), repository.ErrNotFound, "money that left can't settle it")
	require.NoError(t, match(lent, early, false))
	mustExec(t, m.pool, `UPDATE transactions SET deleted=true WHERE id IN ($1,$2)`, second, early)
	require.Equal(t, 400., get(purchase).Received, "a deleted credit stops counting")

	refund.Closed = true
	require.NoError(t, do(func(ctx context.Context, op model.AuditOperation) error {
		return repo.SaveExpected(ctx, op, id, refund, false)
	}))
	require.Equal(t, "closed", get(purchase).Status)
	require.NoError(t, do(func(ctx context.Context, op model.AuditOperation) error {
		return repo.UnmatchExpected(ctx, op, id, first)
	}))
	require.Zero(t, get(purchase).Received)
	stray := model.AuditOperation{ID: uuid.New(), BudgetID: uuid.New(), Kind: "TEST"}
	require.Error(t, repo.DeleteExpected(ctx, stray, id), "another budget can't remove it")
	require.NoError(t, do(func(ctx context.Context, op model.AuditOperation) error { return repo.DeleteExpected(ctx, op, id) }))
	var flows int
	require.NoError(t, m.pool.QueryRow(ctx, `SELECT count(*) FROM expected_payments WHERE budget_id=$1`, b).Scan(&flows))
	require.Equal(t, 1, flows)
	history, err := NewAudit(m.pool).History(ctx, b, nil)
	require.NoError(t, err)
	require.Equal(t, "Amazon", history[0].Changes[0].Label)
}

func TestRefundLimit(t *testing.T) {
	m := newMoneyBudget(t)
	repo := NewExpectedPaymentRepository(m.pool)
	purchase := m.create(t, m.txn(m.checking, nil, "2026-03-01", -1000)).ID
	save := func(id uuid.UUID, amount float64, create, closed bool) error {
		in := model.ExpectedPaymentInput{Party: "Books", Amount: amount, Closed: closed}
		if create {
			in.Kind, in.TransactionID = "refund", &purchase
		}
		return m.audited(func(ctx context.Context, op model.AuditOperation) error {
			return repo.SaveExpected(ctx, op, id, in, create)
		})
	}

	// Exactly one of these simultaneous creates may reserve ₹700.
	start := make(chan struct{})
	results := make(chan error, 2)
	for range 2 {
		go func() {
			<-start
			results <- save(uuid.New(), 700, true, false)
		}()
	}
	close(start)
	first, second := <-results, <-results
	if first != nil {
		first, second = second, first
	}
	require.NoError(t, first)
	require.ErrorIs(t, second, repository.ErrNotFound)
	id := uuid.New()
	require.ErrorIs(t, save(id, 500, true, false), repository.ErrNotFound)
	require.NoError(t, save(id, 300, true, false))
	require.NoError(t, save(id, 299.99, false, false))
	require.ErrorIs(t, save(id, 300.01, false, false), repository.ErrNotFound)
	require.NoError(t, save(id, 299.99, false, true))
	require.NoError(t, save(uuid.New(), 300, true, false))
	require.ErrorIs(t, save(id, 299.99, false, false), repository.ErrNotFound)
}

// Refunds saved before there was a limit can add up to more than the purchase.
func TestRefundsAlreadyOverTheLimit(t *testing.T) {
	m := newMoneyBudget(t)
	repo := NewExpectedPaymentRepository(m.pool)
	purchase := m.create(t, m.txn(m.checking, nil, "2026-03-01", -1000)).ID
	big, small := uuid.New(), uuid.New()
	mustExec(t, m.pool, `INSERT INTO expected_payments(id,budget_id,kind,party,amount,transaction_id) VALUES($1,$3,'refund','Books',700,$4),($2,$3,'refund','Books',500,$4)`, big, small, m.budgetID, purchase)
	save := func(id uuid.UUID, amount float64, note string, closed bool) error {
		return m.audited(func(ctx context.Context, op model.AuditOperation) error {
			return repo.SaveExpected(ctx, op, id, model.ExpectedPaymentInput{Party: "Books", Amount: amount, Note: note, Closed: closed}, false)
		})
	}
	limits := func() map[uuid.UUID]float64 {
		t.Helper()
		list, err := repo.ExpectedPayments(context.Background(), m.budgetID, &purchase, "2026-03-20")
		require.NoError(t, err)
		out := map[uuid.UUID]float64{}
		for _, e := range list {
			if e.RefundLimit != nil {
				out[e.ID] = *e.RefundLimit
			}
		}
		return out
	}
	require.Equal(t, map[uuid.UUID]float64{big: 700, small: 500}, limits(), "each may stay as it is")
	require.NoError(t, save(big, 700, "called them", false), "a note changes no amount")
	require.ErrorIs(t, save(big, 700.01, "", false), repository.ErrNotFound)
	require.NoError(t, save(big, 600, "", false), "lower is always fine")
	require.ErrorIs(t, save(big, 700, "", false), repository.ErrNotFound, "and doesn't come back")
	require.NoError(t, save(big, 600, "", true))
	require.ErrorIs(t, save(big, 600, "", false), repository.ErrNotFound, "opening it again claims its amount again")
	require.NoError(t, save(big, 500, "", false))
	require.Equal(t, map[uuid.UUID]float64{big: 500, small: 500}, limits())
}
