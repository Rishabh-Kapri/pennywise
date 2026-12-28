package postgres

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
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
		mustExec(t, m.pool, `INSERT INTO payees(id,budget_id,name) VALUES($1,$2,$3)`, id, b, name)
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

	checkRefresh := func(want bool) {
		t.Helper()
		got, err := repo.NeedsRefresh(ctx, b, []uuid.UUID{rule.ID}, []string{"2026-03-10"})
		require.NoError(t, err)
		require.Equal(t, want, got)
	}
	checkRefresh(true)
	// Estimate, bill, reminder and payment are one bill.
	require.NoError(t, repo.AddOccurrence(ctx, *rule, "2026-03-10"))
	require.NoError(t, repo.AddOccurrence(ctx, *rule, "2026-03-10"))
	checkRefresh(false)
	bills := list()
	require.Len(t, bills, 1)
	require.True(t, bills[0].Estimated)
	require.Equal(t, "unconfirmed", bills[0].Status)
	notice := model.BillNotice{Biller: "TATA POWER", Amount: 1840.5, DueDate: "2026-03-14"}
	saveNotice(t, repo, b, notice)
	saveNotice(t, repo, b, notice)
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
	checkRefresh(true)
	bills = list()
	checkRefresh(false)
	require.Equal(t, "paid", bills[0].Status)
	require.Equal(t, paid, bills[0].Payment.ID)
	// A replayed reminder doesn't open it again.
	saveNotice(t, repo, b, model.BillNotice{Biller: "Tata Power", Amount: 2000, DueDate: "2026-03-16"})
	bills = list()
	require.Len(t, bills, 1)
	require.Equal(t, "paid", bills[0].Status)
	require.Equal(t, 1840.5, bills[0].Amount)

	// The next estimate follows what was paid. A bill that came first is adopted.
	saveNotice(t, repo, b, model.BillNotice{Biller: "Electricity", Amount: 1700, DueDate: "2026-04-12"})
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
	mustExec(t, m.pool, `UPDATE transactions SET deleted=true WHERE id=$1`, paid)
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
		mustExec(t, m.pool, `INSERT INTO payees(id,budget_id,name) VALUES($1,$2,$3)`, id, m.budgetID, name)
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

func TestCardDues(t *testing.T) {
	ctx := context.Background()
	m := newMoneyBudget(t)
	b, card, statement := m.budgetID, uuid.New(), uuid.New()
	addAccount(t, m.pool, b, card, "Card", "creditCard")
	importStatement := func(id uuid.UUID, closed, due string, total float64) {
		_, err := m.pool.Exec(ctx, `INSERT INTO statement_imports(id,budget_id,file_name,file_hash,status,sections) VALUES($1,$2,'s.pdf','h','ready',
 jsonb_build_array(jsonb_build_object('accountId',$3::text,'statementDate',$4::text,'dueDate',$5::text,'totalDue',$6::numeric,'minimumDue',500,'rows','[]'::jsonb)))`,
			id, b, card.String(), closed, due, total)
		require.NoError(t, err)
	}
	add := func(date string, amount float64, transfer bool) {
		var from *uuid.UUID
		if transfer {
			from = &m.checking
		}
		_, err := m.pool.Exec(ctx, `INSERT INTO transactions(id,budget_id,account_id,date,amount,status,transfer_account_id) VALUES(gen_random_uuid(),$1,$2,$3,$4,'APPROVED',$5)`,
			b, card, date, amount, from)
		require.NoError(t, err)
	}
	repo := NewBillRepository(m.pool)
	due := func() model.CardDue {
		t.Helper()
		list, err := repo.CardDues(ctx, b, "2026-03-20")
		require.NoError(t, err)
		require.Len(t, list, 1)
		return list[0]
	}
	add("2026-02-20", -5000, false)
	importStatement(statement, "2026-03-01", "2026-03-18", 5000)
	importStatement(uuid.New(), "2026-02-01", "2026-02-18", 900)
	add("2026-03-05", -300, false)
	add("2026-03-06", 250, false) // a refund
	add("2026-03-10", 2000, true)
	got := due()
	require.Equal(t, 2000., got.Paid)
	require.Equal(t, 3000., got.Remaining)
	require.Equal(t, 300., got.NewSpending)
	require.Equal(t, "unconfirmed", got.Status)

	// A reminder about the statement isn't a second bill.
	saveNotice(t, repo, b, model.BillNotice{Biller: "HDFC Bank", Amount: 5000, DueDate: "2026-03-18"})
	bills, err := repo.Bills(ctx, b, "2026-01-01", "2026-03-20", "2026-04-20")
	require.NoError(t, err)
	require.Empty(t, bills)

	confirm := func(paid bool) {
		op := model.AuditOperation{ID: uuid.New(), BudgetID: b, Kind: "TEST"}
		require.NoError(t, NewAudit(m.pool).Do(ctx, op, func(ctx context.Context) error {
			return repo.ConfirmCardDue(ctx, op, statement, card, paid)
		}))
	}
	confirm(true)
	require.Equal(t, "paid", due().Status)
	confirm(false)
	add("2026-03-12", 3000, true)
	require.Equal(t, "paid", due().Status)
	// Importing the same statement again changes nothing.
	importStatement(uuid.New(), "2026-03-01", "2026-03-18", 5000)
	require.Equal(t, 5000., due().Paid)
}

func TestBillNoticesFromOneCompany(t *testing.T) {
	ctx := context.Background()
	m := newMoneyBudget(t)
	b := m.budgetID
	repo := NewBillRepository(m.pool)
	list := func() []model.Bill {
		t.Helper()
		bills, err := repo.Bills(ctx, b, "2026-01-01", "2026-03-01", "2026-12-31")
		require.NoError(t, err)
		return bills
	}
	save := func(n model.BillNotice) []model.Bill {
		t.Helper()
		if n.Biller == "" {
			n.Biller = "Zipnet"
		}
		saveNotice(t, repo, b, n)
		return list()
	}
	const home, office = "02244556677", "02299887711"

	// Two connections stay apart, and each reminder finds its own.
	save(model.BillNotice{Amount: 942.82, DueDate: "2026-03-13", Connection: home, SourceKey: "m1"})
	require.Len(t, save(model.BillNotice{Amount: 1178.8, DueDate: "2026-03-13", Connection: office, SourceKey: "m2"}), 2)
	bills := save(model.BillNotice{Amount: 1000, DueDate: "2026-03-14", Connection: home, SourceKey: "m3"})
	require.Len(t, bills, 2)
	require.Equal(t, 1178.8, bills[0].Amount)
	require.Equal(t, 1000., bills[1].Amount)
	require.NotEmpty(t, bills[1].ArrivedOn)

	// The bank's notice has no number: the amount decides, and the bill's own
	// due date stays.
	bills = save(model.BillNotice{Biller: "ZIPNET", Amount: 1000, DueDate: "2026-03-12", Autopay: true})
	require.Len(t, bills, 2)
	require.True(t, bills[1].Autopay)
	require.Equal(t, "2026-03-14", bills[1].DueDate)
	require.Equal(t, home, bills[1].Connection)

	// Any other amount could be either, so it asks, once.
	for range 2 {
		bills = save(model.BillNotice{Amount: 555, DueDate: "2026-03-15", SourceKey: "m4"})
		require.Len(t, bills, 3)
	}
	require.Contains(t, bills[2].Problem, "may be the Zipnet bill")

	do := func(id uuid.UUID, in model.BillInput) {
		t.Helper()
		op := model.AuditOperation{ID: uuid.New(), BudgetID: b, Kind: "TEST"}
		require.NoError(t, NewAudit(m.pool).Do(ctx, op, func(ctx context.Context) error { return repo.SaveBill(ctx, op, id, in, false) }))
	}
	do(bills[2].ID, model.BillInput{Party: "Zipnet", Amount: 555, DueDate: "2026-03-15"})
	require.Empty(t, list()[2].Problem)

	// One that couldn't be read has no amount or date. Reading it again
	// replaces it; dismissing it keeps it away.
	bills = save(model.BillNotice{Biller: "Citypower", Problem: "Locked.", SourceKey: "m5"})
	require.True(t, bills[len(bills)-1].FromMessage)
	from, err := repo.BillSource(ctx, b, bills[len(bills)-1].ID)
	require.NoError(t, err)
	require.Equal(t, "m5", from)
	_, err = repo.BillSource(ctx, uuid.New(), bills[len(bills)-1].ID)
	require.ErrorIs(t, err, repository.ErrNotFound, "another budget's bill")
	require.Len(t, bills, 4)
	require.Equal(t, "Locked.", bills[3].Problem)
	require.Zero(t, bills[3].Amount)
	require.Empty(t, bills[3].DueDate)
	require.NoError(t, repo.MatchPayments(ctx, &b))
	bills = save(model.BillNotice{Biller: "Citypower", Amount: 2317, DueDate: "2026-03-30", SourceKey: "m5"})
	require.Len(t, bills, 4)
	require.Empty(t, bills[3].Problem)
	bills = save(model.BillNotice{Biller: "Gas", Problem: "Locked.", SourceKey: "m6"})
	do(bills[4].ID, model.BillInput{Closed: "dismissed"})
	require.Len(t, save(model.BillNotice{Biller: "Gas", Problem: "Locked.", SourceKey: "m6"}), 4)

	// A failed autopay marks the bill it was for.
	bills = save(model.BillNotice{Biller: "Citypower", Amount: 2317, DueDate: "2026-03-30", Problem: "Failed.", SourceKey: "m7"})
	require.Len(t, bills, 4)
	require.Equal(t, "Failed.", bills[3].Problem)
}

func saveNotice(t *testing.T, repo repository.BillRepository, b uuid.UUID, n model.BillNotice) uuid.UUID {
	t.Helper()
	id, err := repo.SaveNotice(t.Context(), b, n)
	require.NoError(t, err)
	require.NotEqual(t, uuid.Nil, id)
	return id
}

func TestBillFiles(t *testing.T) {
	ctx := t.Context()
	m := newMoneyBudget(t)
	b := m.budgetID
	repo, docs := NewBillRepository(m.pool), NewTransactionDocumentRepository(m.pool)
	payee := uuid.New()
	_, err := m.pool.Exec(ctx, `INSERT INTO payees(id,budget_id,name) VALUES($1,$2,'Sky net')`, payee, b)
	require.NoError(t, err)
	pay := func(date string) uuid.UUID {
		id := uuid.New()
		_, err := m.pool.Exec(ctx, `INSERT INTO transactions(id,budget_id,account_id,date,amount,status,payee_id) VALUES($1,$2,$3,$4,-500,'APPROVED',$5)`, id, b, m.checking, date, payee)
		require.NoError(t, err)
		return id
	}
	pdf := model.BillFile{ID: uuid.New(), FileName: "a.pdf", Size: 4, Mailbox: "Me@example.com", SourceKey: "email:gmail:1", StoragePath: "x/a.pdf"}
	add := func(bill uuid.UUID, want bool) {
		t.Helper()
		added, err := repo.AddBillFile(ctx, b, bill, pdf)
		require.NoError(t, err)
		require.Equal(t, want, added)
	}
	files := func(bill uuid.UUID) []model.BillFile {
		t.Helper()
		got, err := repo.BillFiles(ctx, b, bill)
		require.NoError(t, err)
		return got
	}

	// Reading the email again replaces the bill, and the file follows.
	unread := saveNotice(t, repo, b, model.BillNotice{Biller: "Sky net", Problem: "Locked.", SourceKey: pdf.SourceKey})
	add(unread, true)
	bill := saveNotice(t, repo, b, model.BillNotice{Biller: "Sky net", Amount: 500, DueDate: "2026-03-10", SourceKey: pdf.SourceKey})
	require.NotEqual(t, unread, bill)
	kept, err := repo.KeepBillFiles(ctx, b, bill, pdf.SourceKey)
	require.NoError(t, err)
	require.Equal(t, []int{0}, kept)
	add(bill, false)
	require.Len(t, files(bill), 1)
	require.Equal(t, "me@example.com", files(bill)[0].Mailbox)
	_, err = repo.BillFiles(ctx, uuid.New(), bill)
	require.ErrorIs(t, err, repository.ErrNotFound, "another budget")

	// It goes on the payment, for people who may read that mailbox.
	first, second := pay("2026-03-09"), pay("2026-06-09")
	me := utils.WithReadableMailboxes(ctx, []string{"me@example.com"})
	on := func(ctx context.Context, txn uuid.UUID) []model.TransactionDocument {
		t.Helper()
		got, err := docs.GetByTransactionId(ctx, b, txn)
		require.NoError(t, err)
		return got
	}
	settle := func(txn *uuid.UUID) {
		t.Helper()
		_, err := m.pool.Exec(ctx, `UPDATE bills SET transaction_id=$2 WHERE id=$1`, bill, txn)
		require.NoError(t, err)
		for range 2 {
			require.NoError(t, repo.AttachBillFiles(ctx, &b))
		}
	}
	settle(&first)
	require.Len(t, on(me, first), 1)
	require.Equal(t, "Skynet_20260310.pdf", on(me, first)[0].FileName)
	require.True(t, on(me, first)[0].FromBill)
	require.Empty(t, on(utils.WithOriginalReaders(ctx, []uuid.UUID{uuid.New()}), first), "sharing documents doesn't share a mailbox")
	page, err := docs.Search(me, b, model.DocumentFilter{Search: "skynet"})
	require.NoError(t, err)
	require.Equal(t, 1, page.Total)

	// It follows the bill to another payment, or off it.
	settle(&second)
	require.Empty(t, on(me, first))
	require.Len(t, on(me, second), 1)
	settle(nil)
	require.Empty(t, on(me, second))
	require.Len(t, files(bill), 1, "the bill keeps it")

	// One the user deletes stays away.
	settle(&first)
	require.ErrorIs(t, docs.DeleteById(ctx, b, pdf.ID), repository.ErrNotFound, "someone who can't see it can't delete it")
	require.NoError(t, docs.DeleteById(me, b, pdf.ID))
	require.NoError(t, repo.AttachBillFiles(ctx, nil))
	require.Empty(t, on(me, first))
	require.Empty(t, files(bill))
}
