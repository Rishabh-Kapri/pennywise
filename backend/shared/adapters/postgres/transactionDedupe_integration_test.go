package postgres

import (
	"context"
	"errors"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTransactionRepo_CreateDeduped(t *testing.T) {
	pool, repo, s := setup(t)
	ctx := context.Background()

	t.Run("first insert creates", func(t *testing.T) {
		in := newTxn(s, "2026-10-12", -99)
		in.DedupeHash = ptr("hash-a")
		got, created, err := repo.CreateDeduped(ctx, in)
		require.NoError(t, err)
		assert.True(t, created)
		assert.NotEqual(t, uuid.Nil, got.ID)
	})

	t.Run("find by hash", func(t *testing.T) {
		in := newTxn(s, "2026-10-12", -99)
		in.DedupeHash = ptr("hash-find")
		first, _, err := repo.CreateDeduped(ctx, in)
		require.NoError(t, err)

		found, err := repo.FindByDedupeHash(ctx, s.budgetID, "hash-find")
		require.NoError(t, err)
		require.NotNil(t, found)
		assert.Equal(t, first.ID, found.ID)

		missing, err := repo.FindByDedupeHash(ctx, s.budgetID, "hash-missing")
		require.NoError(t, err)
		assert.Nil(t, missing)
	})

	t.Run("same hash returns the existing row", func(t *testing.T) {
		in := newTxn(s, "2026-10-12", -99)
		in.DedupeHash = ptr("hash-b")
		first, created, err := repo.CreateDeduped(ctx, in)
		require.NoError(t, err)
		require.True(t, created)

		in.Amount = -1 // a retry with drifted fields still maps onto the first row
		again, created, err := repo.CreateDeduped(ctx, in)
		require.NoError(t, err)
		assert.False(t, created)
		assert.Equal(t, first.ID, again.ID)
		assert.Equal(t, -99.0, again.Amount)

		all, err := repo.GetAll(ctx, s.budgetID, nil)
		require.NoError(t, err)
		n := 0
		for _, txn := range all {
			if txn.ID == first.ID {
				n++
			}
		}
		assert.Equal(t, 1, n)
	})

	t.Run("no hash always inserts", func(t *testing.T) {
		in := newTxn(s, "2026-10-12", -5)
		a, createdA, err := repo.CreateDeduped(ctx, in)
		require.NoError(t, err)
		in.DedupeHash = ptr("")
		b, createdB, err := repo.CreateDeduped(ctx, in)
		require.NoError(t, err)
		assert.True(t, createdA && createdB)
		assert.NotEqual(t, a.ID, b.ID)
	})

	t.Run("hash is per budget", func(t *testing.T) {
		other := newSeed(t, pool)
		in := newTxn(s, "2026-10-12", -7)
		in.DedupeHash = ptr("hash-shared")
		_, created, err := repo.CreateDeduped(ctx, in)
		require.NoError(t, err)
		require.True(t, created)

		foreign := newTxn(other, "2026-10-12", -7)
		foreign.DedupeHash = ptr("hash-shared")
		_, created, err = repo.CreateDeduped(ctx, foreign)
		require.NoError(t, err)
		assert.True(t, created)
	})

	t.Run("a deleted row frees its hash", func(t *testing.T) {
		in := newTxn(s, "2026-10-12", -8)
		in.DedupeHash = ptr("hash-deleted")
		first, _, err := repo.CreateDeduped(ctx, in)
		require.NoError(t, err)
		require.NoError(t, repo.DeleteById(ctx, s.budgetID, first.ID))

		second, created, err := repo.CreateDeduped(ctx, in)
		require.NoError(t, err)
		assert.True(t, created)
		assert.NotEqual(t, first.ID, second.ID)
	})

	t.Run("plain Create on a taken hash violates the unique index", func(t *testing.T) {
		in := newTxn(s, "2026-10-12", -9)
		in.DedupeHash = ptr("hash-unique")
		mustCreate(t, repo, in)
		_, err := repo.Create(ctx, in)
		assert.Error(t, err)
	})

	t.Run("a conflict inside a transaction leaves it usable", func(t *testing.T) {
		in := newTxn(s, "2026-10-12", -11)
		in.DedupeHash = ptr("hash-in-tx")
		mustCreate(t, repo, in)

		var after model.Transaction
		err := NewDBTxn(pool).Do(ctx, func(ctx context.Context) error {
			if _, created, err := repo.CreateDeduped(ctx, in); err != nil || created {
				return errors.Join(err, errors.New("expected an existing row"))
			}
			created, err := repo.Create(ctx, newTxn(s, "2026-10-12", -12))
			if err != nil {
				return err
			}
			after = created[0]
			return nil
		})
		require.NoError(t, err, "ON CONFLICT DO NOTHING must not abort the transaction")
		_, err = repo.GetById(ctx, s.budgetID, after.ID)
		assert.NoError(t, err)
	})
}
