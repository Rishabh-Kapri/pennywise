package postgres

import (
	"context"
	"sort"
	"testing"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTxn(s seed, date string, amount float64) model.Transaction {
	return model.Transaction{
		BudgetID:   s.budgetID,
		Date:       model.Date(date),
		AccountID:  &s.accountID,
		PayeeID:    &s.payeeID,
		CategoryID: &s.categoryID,
		Amount:     amount,
		Status:     model.TransactionStatusManual,
	}
}

func mustCreate(t *testing.T, repo repository.TransactionRepository, txn model.Transaction) model.Transaction {
	t.Helper()
	created, err := repo.Create(context.Background(), txn)
	require.NoError(t, err)
	require.Len(t, created, 1)
	return created[0]
}

func ids(txns []model.Transaction) []uuid.UUID {
	out := make([]uuid.UUID, len(txns))
	for i, txn := range txns {
		out[i] = txn.ID
	}
	return out
}

func setup(t *testing.T) (*pgxpool.Pool, repository.TransactionRepository, seed) {
	t.Helper()
	pool := testPool(t)
	return pool, NewTransactionRepository(pool), newSeed(t, pool)
}

func TestTransactionRepo_CreateAndGetByIdRoundTripsEveryField(t *testing.T) {
	_, repo, s := setup(t)
	ctx := context.Background()
	tag1, tag2 := uuid.New(), uuid.New()
	lat, lng := 12.9716, 77.5946
	src := model.LocationSourceAuto
	in := newTxn(s, "2026-10-12", -249.5)
	in.Note = "flat white"
	in.Status = model.TransactionStatusUnapproved
	in.DedupeHash = ptr("hash-roundtrip")
	in.RawBankText = ptr("Rs 249.50 debited at BLUE TOKAI")
	in.Summary = ptr("Coffee")
	in.TagIDs = []uuid.UUID{tag1, tag2}
	in.LocationLat, in.LocationLng, in.LocationName, in.LocationSource = &lat, &lng, ptr("Indiranagar"), &src

	created := mustCreate(t, repo, in)
	assert.NotEqual(t, uuid.Nil, created.ID)
	assert.Equal(t, -249.5, created.Amount)
	assert.Equal(t, model.TransactionStatusUnapproved, created.Status)
	assert.Equal(t, "Coffee", *created.Summary)

	got, err := repo.GetById(ctx, s.budgetID, created.ID)
	require.NoError(t, err)
	assert.Equal(t, s.budgetID, got.BudgetID)
	assert.Equal(t, model.Date("2026-10-12"), got.Date)
	assert.Equal(t, -249.5, got.Amount)
	assert.Equal(t, "flat white", got.Note)
	assert.Equal(t, model.TransactionStatusUnapproved, got.Status)
	assert.Equal(t, in.RawBankText, got.RawBankText)
	assert.Equal(t, in.Summary, got.Summary)
	assert.ElementsMatch(t, []uuid.UUID{tag1, tag2}, got.TagIDs)
	assert.Equal(t, &lat, got.LocationLat)
	assert.Equal(t, &lng, got.LocationLng)
	assert.Equal(t, "Indiranagar", *got.LocationName)
	assert.Equal(t, model.LocationSourceAuto, *got.LocationSource)
	assert.Equal(t, "HDFC Savings", *got.AccountName)
	assert.Equal(t, "Blue Tokai", *got.PayeeName)
	assert.Equal(t, "Eating Out", *got.CategoryName)
	assert.False(t, got.CreatedAt.IsZero())
}

func TestTransactionRepo_AmountKeepsTwoDecimals(t *testing.T) {
	_, repo, s := setup(t)
	created := mustCreate(t, repo, newTxn(s, "2026-10-12", 1024.505))
	got, err := repo.GetById(context.Background(), s.budgetID, created.ID)
	require.NoError(t, err)
	assert.Equal(t, 1024.51, got.Amount, "amount is NUMERIC(12,2): values round to paise")
}

func TestTransactionRepo_CreateWithoutCategoryOrPayee(t *testing.T) {
	_, repo, s := setup(t)
	in := newTxn(s, "2026-10-12", 5000)
	in.CategoryID, in.PayeeID = nil, nil
	created := mustCreate(t, repo, in)

	got, err := repo.GetById(context.Background(), s.budgetID, created.ID)
	require.NoError(t, err)
	assert.Nil(t, got.CategoryID)
	assert.Nil(t, got.CategoryName)
	assert.Nil(t, got.PayeeName)
}

// note is nullable; rows written outside Create (COPY, imports, legacy data)
// can hold NULL, and one such row must not break reading the budget.
func TestTransactionRepo_NullNoteReadsAsEmpty(t *testing.T) {
	pool, repo, s := setup(t)
	ctx := context.Background()
	id := uuid.New()
	mustExec(t, pool, `INSERT INTO transactions (id, budget_id, date, account_id, amount, note)
		VALUES ($1, $2, '2026-10-12', $3, -1, NULL)`, id, s.budgetID, s.accountID)

	got, err := repo.GetById(ctx, s.budgetID, id)
	require.NoError(t, err)
	assert.Equal(t, "", got.Note)

	all, err := repo.GetAll(ctx, s.budgetID, nil)
	require.NoError(t, err)
	assert.Len(t, all, 1)

	page, err := repo.GetAllNormalized(ctx, s.budgetID, &model.TransactionFilter{})
	require.NoError(t, err)
	assert.Len(t, page.Data, 1)
}

func TestTransactionRepo_CreateRejectsForeignKeysAndBadStatus(t *testing.T) {
	_, repo, s := setup(t)
	ctx := context.Background()

	missingAccount := newTxn(s, "2026-10-12", -1)
	missingAccount.AccountID = ptr(uuid.New())
	_, err := repo.Create(ctx, missingAccount)
	assert.Error(t, err, "account_id must reference an account")

	badStatus := newTxn(s, "2026-10-12", -1)
	badStatus.Status = "PENDING"
	_, err = repo.Create(ctx, badStatus)
	assert.Error(t, err, "status is an enum")
}

func TestTransactionRepo_GetByIdNotFoundCases(t *testing.T) {
	pool, repo, s := setup(t)
	ctx := context.Background()
	other := newSeed(t, pool)
	created := mustCreate(t, repo, newTxn(s, "2026-10-12", -10))

	cases := map[string]struct{ budget, id uuid.UUID }{
		"unknown id":          {s.budgetID, uuid.New()},
		"another budget's id": {other.budgetID, created.ID},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := repo.GetById(ctx, c.budget, c.id)
			assert.Nil(t, got)
			assert.ErrorIs(t, err, repository.ErrNotFound)
			assert.ErrorIs(t, err, pgx.ErrNoRows, "the pgx sentinel still matches during migration")
		})
	}

	t.Run("soft-deleted", func(t *testing.T) {
		require.NoError(t, repo.DeleteById(ctx, s.budgetID, created.ID))
		_, err := repo.GetById(ctx, s.budgetID, created.ID)
		assert.ErrorIs(t, err, repository.ErrNotFound)
	})
}

func TestTransactionRepo_UpdateRewritesFieldsAndBumpsUpdatedAt(t *testing.T) {
	_, repo, s := setup(t)
	ctx := context.Background()
	created := mustCreate(t, repo, newTxn(s, "2026-10-12", -10))
	before, err := repo.GetById(ctx, s.budgetID, created.ID)
	require.NoError(t, err)
	time.Sleep(5 * time.Millisecond)

	edit := *before
	edit.Date = "2026-10-14"
	edit.Amount = -42.25
	edit.Note = "edited"
	edit.PayeeID, edit.CategoryID, edit.AccountID = &s.payee2ID, &s.category2, &s.account2ID
	edit.Status = model.TransactionStatusApproved
	edit.TagIDs = []uuid.UUID{uuid.New()}
	require.NoError(t, repo.Update(ctx, s.budgetID, created.ID, edit))

	after, err := repo.GetById(ctx, s.budgetID, created.ID)
	require.NoError(t, err)
	assert.Equal(t, model.Date("2026-10-14"), after.Date)
	assert.Equal(t, -42.25, after.Amount)
	assert.Equal(t, "edited", after.Note)
	assert.Equal(t, "Swiggy", *after.PayeeName)
	assert.Equal(t, "Groceries", *after.CategoryName)
	assert.Equal(t, "HDFC Card", *after.AccountName)
	assert.Equal(t, model.TransactionStatusApproved, after.Status)
	assert.Equal(t, edit.TagIDs, after.TagIDs)
	assert.True(t, after.UpdatedAt.After(before.UpdatedAt))
	assert.Equal(t, before.CreatedAt, after.CreatedAt)
}

func TestTransactionRepo_EveryWriteBumpsTheVersion(t *testing.T) {
	_, repo, s := setup(t)
	ctx := context.Background()
	created := mustCreate(t, repo, newTxn(s, "2026-10-12", -10))
	assert.Equal(t, int64(1), created.Version, "a new transaction starts at 1")

	version := func() int64 {
		t.Helper()
		v, err := repo.LockVersion(ctx, s.budgetID, created.ID)
		require.NoError(t, err)
		return v
	}
	require.Equal(t, int64(1), version())

	got, err := repo.GetById(ctx, s.budgetID, created.ID)
	require.NoError(t, err)
	got.Note = "edited"
	require.NoError(t, repo.Update(ctx, s.budgetID, created.ID, *got))
	assert.Equal(t, int64(2), version(), "Update")

	lat, lng := 12.97, 77.64
	require.NoError(t, repo.UpdateLocation(ctx, s.budgetID, created.ID, &lat, &lng, nil, nil))
	assert.Equal(t, int64(3), version(), "UpdateLocation")

	moved, err := repo.TransitionStatus(ctx, s.budgetID, created.ID, model.TransactionStatusManual, model.TransactionStatusApproved)
	require.NoError(t, err)
	require.True(t, moved)
	assert.Equal(t, int64(4), version(), "TransitionStatus")

	listed, err := repo.GetAllNormalized(ctx, s.budgetID, nil)
	require.NoError(t, err)
	require.Len(t, listed.Data, 1)
	assert.Equal(t, int64(4), listed.Data[0].Version, "the list carries each row's version")

	require.NoError(t, repo.DeleteById(ctx, s.budgetID, created.ID))
	_, err = repo.LockVersion(ctx, s.budgetID, created.ID)
	assert.ErrorIs(t, err, repository.ErrNotFound, "a deleted transaction has no version to check")
}

func TestTransactionRepo_LockVersionIsBudgetScoped(t *testing.T) {
	pool, repo, s := setup(t)
	other := newSeed(t, pool)
	created := mustCreate(t, repo, newTxn(s, "2026-10-12", -10))

	_, err := repo.LockVersion(context.Background(), other.budgetID, created.ID)
	assert.ErrorIs(t, err, repository.ErrNotFound)
}

func TestTransactionRepo_LinksTransferLegs(t *testing.T) {
	_, repo, s := setup(t)
	ctx := context.Background()
	leg := mustCreate(t, repo, newTxn(s, "2026-10-12", -1000))
	counter := newTxn(s, "2026-10-12", 1000)
	counter.AccountID, counter.CategoryID = &s.account2ID, nil
	counter.TransferAccountID, counter.TransferTransactionID = &s.accountID, &leg.ID
	counterpart := mustCreate(t, repo, counter)

	got, err := repo.GetById(ctx, s.budgetID, leg.ID)
	require.NoError(t, err)
	got.TransferAccountID, got.TransferTransactionID = &s.account2ID, &counterpart.ID
	require.NoError(t, repo.Update(ctx, s.budgetID, leg.ID, *got))

	linked, err := repo.GetById(ctx, s.budgetID, leg.ID)
	require.NoError(t, err)
	assert.Equal(t, counterpart.ID, *linked.TransferTransactionID)
	assert.Equal(t, s.account2ID, *linked.TransferAccountID)
}

func TestTransactionRepo_UpdateLocationSetsAndClears(t *testing.T) {
	_, repo, s := setup(t)
	ctx := context.Background()
	created := mustCreate(t, repo, newTxn(s, "2026-10-12", -10))
	lat, lng, name := 12.97, 77.64, "Office"
	manual := model.LocationSourceManual

	require.NoError(t, repo.UpdateLocation(ctx, s.budgetID, created.ID, &lat, &lng, &name, &manual))
	got, err := repo.GetById(ctx, s.budgetID, created.ID)
	require.NoError(t, err)
	assert.Equal(t, lat, *got.LocationLat)
	assert.Equal(t, "Office", *got.LocationName)
	assert.Equal(t, model.LocationSourceManual, *got.LocationSource)
	assert.Equal(t, -10.0, got.Amount, "other fields are untouched")

	require.NoError(t, repo.UpdateLocation(ctx, s.budgetID, created.ID, nil, nil, nil, nil))
	got, err = repo.GetById(ctx, s.budgetID, created.ID)
	require.NoError(t, err)
	assert.Nil(t, got.LocationLat)
	assert.Nil(t, got.LocationLng)
	assert.Nil(t, got.LocationName)
	assert.Nil(t, got.LocationSource)
}

func TestTransactionRepo_DeleteByIdIsASoftDelete(t *testing.T) {
	pool, repo, s := setup(t)
	ctx := context.Background()
	created := mustCreate(t, repo, newTxn(s, "2026-10-12", -10))

	require.NoError(t, repo.DeleteById(ctx, s.budgetID, created.ID))

	var deleted bool
	require.NoError(t, pool.QueryRow(ctx, `SELECT deleted FROM transactions WHERE id = $1`, created.ID).Scan(&deleted))
	assert.True(t, deleted, "the row is kept and flagged")
	all, err := repo.GetAll(ctx, s.budgetID, nil)
	require.NoError(t, err)
	assert.NotContains(t, ids(all), created.ID)
}

func TestTransactionRepo_WritesReportNotFoundForMissingRows(t *testing.T) {
	pool, repo, s := setup(t)
	ctx := context.Background()
	other := newSeed(t, pool)
	foreign := mustCreate(t, repo, newTxn(other, "2026-10-12", -10))
	lat, lng := 1.0, 2.0

	writes := map[string]func(id uuid.UUID) error{
		"Update": func(id uuid.UUID) error {
			return repo.Update(ctx, s.budgetID, id, newTxn(s, "2026-10-12", -1))
		},
		"UpdateLocation": func(id uuid.UUID) error {
			return repo.UpdateLocation(ctx, s.budgetID, id, &lat, &lng, nil, nil)
		},
		"DeleteById": func(id uuid.UUID) error {
			return repo.DeleteById(ctx, s.budgetID, id)
		},
	}
	names := make([]string, 0, len(writes))
	for name := range writes {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		write := writes[name]
		t.Run(name+"/unknown id", func(t *testing.T) {
			assert.ErrorIs(t, write(uuid.New()), repository.ErrNotFound)
		})
		t.Run(name+"/another budget's row", func(t *testing.T) {
			assert.ErrorIs(t, write(foreign.ID), repository.ErrNotFound)
		})
	}

	untouched, err := repo.GetById(ctx, other.budgetID, foreign.ID)
	require.NoError(t, err, "a write scoped to one budget never reaches another")
	assert.Equal(t, -10.0, untouched.Amount)
	assert.Nil(t, untouched.LocationLat)
}

func TestTransactionRepo_TransitionStatusMovesOnlyFromTheExpectedStatus(t *testing.T) {
	_, repo, s := setup(t)
	ctx := context.Background()
	in := newTxn(s, "2026-10-12", -100)
	in.Status = model.TransactionStatusUnapproved
	created := mustCreate(t, repo, in)
	before, err := repo.GetById(ctx, s.budgetID, created.ID)
	require.NoError(t, err)

	moved, err := repo.TransitionStatus(ctx, s.budgetID, created.ID,
		model.TransactionStatusUnapproved, model.TransactionStatusApproved)
	require.NoError(t, err)
	assert.True(t, moved)

	// A second request that read UNAPPROVED loses: the row has moved on.
	moved, err = repo.TransitionStatus(ctx, s.budgetID, created.ID,
		model.TransactionStatusUnapproved, model.TransactionStatusRejected)
	require.NoError(t, err)
	assert.False(t, moved)

	got, err := repo.GetById(ctx, s.budgetID, created.ID)
	require.NoError(t, err)
	assert.Equal(t, model.TransactionStatusApproved, got.Status)
	assert.Equal(t, before.UpdatedAt, got.UpdatedAt, "a review decision doesn't reorder the list")

	_, err = repo.TransitionStatus(ctx, s.budgetID, created.ID, model.TransactionStatusApproved, "PENDING")
	assert.Error(t, err, "status is an enum")
}

func TestTransactionRepo_TransitionStatusSkipsDeletedAndOtherBudgets(t *testing.T) {
	_, repo, s := setup(t)
	ctx := context.Background()
	in := newTxn(s, "2026-10-12", -100)
	in.Status = model.TransactionStatusUnapproved
	created := mustCreate(t, repo, in)

	moved, err := repo.TransitionStatus(ctx, uuid.New(), created.ID,
		model.TransactionStatusUnapproved, model.TransactionStatusApproved)
	require.NoError(t, err)
	assert.False(t, moved, "another budget's id must not move it")

	require.NoError(t, repo.DeleteById(ctx, s.budgetID, created.ID))
	moved, err = repo.TransitionStatus(ctx, s.budgetID, created.ID,
		model.TransactionStatusUnapproved, model.TransactionStatusApproved)
	require.NoError(t, err)
	assert.False(t, moved, "a deleted transaction can't change status")
}
