package postgres

import (
	"context"
	"fmt"
	"sort"
	"testing"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// sortOrder reaches ORDER BY; it must be reduced to ASC/DESC, never spliced.
func TestTransactionRepo_GetAllNormalizedSanitisesSortOrder(t *testing.T) {
	_, repo, s := setup(t)
	ctx := context.Background()
	older := mustCreate(t, repo, newTxn(s, "2026-10-10", -1))
	newer := mustCreate(t, repo, newTxn(s, "2026-10-12", -1))

	for _, order := range []string{"", "desc", "DESC; DROP TABLE transactions; --", "sideways"} {
		page, err := repo.GetAllNormalized(ctx, s.budgetID, &model.TransactionFilter{SortOrder: order})
		require.NoError(t, err, "sortOrder %q", order)
		assert.Equal(t, []uuid.UUID{newer.ID, older.ID}, ids(page.Data), "sortOrder %q sorts newest first", order)
	}
	page, err := repo.GetAllNormalized(ctx, s.budgetID, &model.TransactionFilter{SortOrder: " asc "})
	require.NoError(t, err)
	assert.Equal(t, []uuid.UUID{older.ID, newer.ID}, ids(page.Data))
}

func TestTransactionRepo_GetAllScopesFiltersAndOrders(t *testing.T) {
	pool, repo, s := setup(t)
	ctx := context.Background()
	other := newSeed(t, pool)

	oct10 := mustCreate(t, repo, newTxn(s, "2026-10-10", -10))
	oct12 := mustCreate(t, repo, newTxn(s, "2026-10-12", -20))
	cardTxn := newTxn(s, "2026-10-11", -30)
	cardTxn.AccountID = &s.account2ID
	oct11card := mustCreate(t, repo, cardTxn)
	deleted := mustCreate(t, repo, newTxn(s, "2026-10-13", -40))
	require.NoError(t, repo.DeleteById(ctx, s.budgetID, deleted.ID))
	mustCreate(t, repo, newTxn(other, "2026-10-12", -50))

	t.Run("budget scoped, live rows, newest first", func(t *testing.T) {
		all, err := repo.GetAll(ctx, s.budgetID, nil)
		require.NoError(t, err)
		assert.Equal(t, []uuid.UUID{oct12.ID, oct11card.ID, oct10.ID}, ids(all))
	})

	t.Run("account filter", func(t *testing.T) {
		got, err := repo.GetAll(ctx, s.budgetID, &model.TransactionFilter{AccountIDs: []uuid.UUID{s.account2ID}})
		require.NoError(t, err)
		assert.Equal(t, []uuid.UUID{oct11card.ID}, ids(got))
	})

	t.Run("inclusive date range", func(t *testing.T) {
		got, err := repo.GetAll(ctx, s.budgetID, &model.TransactionFilter{
			StartDate: ptr("2026-10-11"), EndDate: ptr("2026-10-12"),
		})
		require.NoError(t, err)
		assert.Equal(t, []uuid.UUID{oct12.ID, oct11card.ID}, ids(got))
	})

	t.Run("all filters combined", func(t *testing.T) {
		got, err := repo.GetAll(ctx, s.budgetID, &model.TransactionFilter{
			AccountIDs: []uuid.UUID{s.accountID}, StartDate: ptr("2026-10-11"), EndDate: ptr("2026-10-30"),
		})
		require.NoError(t, err)
		assert.Equal(t, []uuid.UUID{oct12.ID}, ids(got))
	})

	t.Run("empty budget", func(t *testing.T) {
		got, err := repo.GetAll(ctx, uuid.New(), nil)
		require.NoError(t, err)
		assert.Empty(t, got)
	})
}

func TestTransactionRepo_GetAllNormalizedWithoutFilter(t *testing.T) {
	_, repo, s := setup(t)
	mustCreate(t, repo, newTxn(s, "2026-10-12", -20))

	page, err := repo.GetAllNormalized(context.Background(), s.budgetID, nil)

	require.NoError(t, err)
	assert.Equal(t, 1, page.Total)
	assert.Len(t, page.Data, 1)
}

func TestTransactionRepo_GetAllNormalizedCarriesTheSourceTime(t *testing.T) {
	pool, repo, s := setup(t)
	ctx := context.Background()

	timed := mustCreate(t, repo, newTxn(s, "2026-10-12", -20))
	dateOnly := mustCreate(t, repo, newTxn(s, "2026-10-11", -30))
	byHand := mustCreate(t, repo, newTxn(s, "2026-10-10", -40))

	// timed has a source without a time (its email) and a later one with it
	// (its SMS); dateOnly has only the first kind.
	at := time.Date(2026, 10, 12, 14, 35, 0, 0, time.UTC)
	mustExec(t, pool, `
		INSERT INTO transaction_sources (budget_id, transaction_id, kind, raw_text, occurred_at, created_at) VALUES
		($1, $2, 'EMAIL', 'email', NULL, now() - interval '1 minute'),
		($1, $2, 'SMS', 'sms', $4, now()),
		($1, $3, 'EMAIL', 'email', NULL, now())`, s.budgetID, timed.ID, dateOnly.ID, at)

	page, err := repo.GetAllNormalized(ctx, s.budgetID, &model.TransactionFilter{SortOrder: "DESC"})
	require.NoError(t, err)
	byID := map[uuid.UUID]model.Transaction{}
	for _, txn := range page.Data {
		byID[txn.ID] = txn
	}
	require.NotNil(t, byID[timed.ID].OccurredAt)
	assert.True(t, byID[timed.ID].OccurredAt.Equal(at))
	assert.Nil(t, byID[dateOnly.ID].OccurredAt)
	assert.Nil(t, byID[byHand.ID].OccurredAt)
}

func TestTransactionRepo_GetAllNormalizedFiltersAndDerivedColumns(t *testing.T) {
	pool, repo, s := setup(t)
	ctx := context.Background()
	tag := uuid.New()

	coffee := newTxn(s, "2026-10-10", -200)
	coffee.Note = "Morning COFFEE run"
	coffee.TagIDs = []uuid.UUID{tag}
	coffee = mustCreate(t, repo, coffee)

	salary := newTxn(s, "2026-10-11", 50000)
	salary.PayeeID, salary.CategoryID = &s.payee2ID, &s.category2
	salary = mustCreate(t, repo, salary)

	card := newTxn(s, "2026-10-12", -300)
	card.AccountID = &s.account2ID
	card.TagIDs = []uuid.UUID{uuid.New()}
	card = mustCreate(t, repo, card)

	query := func(f *model.TransactionFilter) model.PaginatedResponse[model.Transaction] {
		t.Helper()
		if f.SortOrder == "" {
			f.SortOrder = "DESC"
		}
		page, err := repo.GetAllNormalized(ctx, s.budgetID, f)
		require.NoError(t, err)
		return page
	}

	t.Run("inflow and outflow split", func(t *testing.T) {
		page := query(&model.TransactionFilter{})
		require.Equal(t, 3, page.Total)
		byID := map[uuid.UUID]model.Transaction{}
		for _, txn := range page.Data {
			byID[txn.ID] = txn
		}
		assert.Equal(t, [2]float64{0, 200}, [2]float64{byID[coffee.ID].Inflow, byID[coffee.ID].Outflow})
		assert.Equal(t, [2]float64{50000, 0}, [2]float64{byID[salary.ID].Inflow, byID[salary.ID].Outflow})
		assert.Equal(t, "Blue Tokai", *byID[coffee.ID].PayeeName)
		assert.Zero(t, byID[coffee.ID].Balance, "balance is only computed for an account filter")
	})

	t.Run("totals cover every matching row, not just the page", func(t *testing.T) {
		page := query(&model.TransactionFilter{Limit: 1})
		require.Len(t, page.Data, 1)
		require.NotNil(t, page.Totals)
		assert.Equal(t, model.AmountTotals{Inflow: 50000, Outflow: 500}, *page.Totals)

		page = query(&model.TransactionFilter{PayeeIDs: []uuid.UUID{s.payeeID}})
		require.NotNil(t, page.Totals)
		assert.Equal(t, model.AmountTotals{Inflow: 0, Outflow: 500}, *page.Totals)

		page = query(&model.TransactionFilter{Note: ptr("no such note")})
		require.NotNil(t, page.Totals)
		assert.Equal(t, model.AmountTotals{}, *page.Totals, "no match sums to zero, not null")
	})

	t.Run("reward points come from the matched statement lines", func(t *testing.T) {
		// the card purchase earned 12 points; the salary's line printed none
		for _, src := range []struct {
			txn    uuid.UUID
			points *int
		}{{card.ID, ptr(12)}, {salary.ID, nil}} {
			_, err := pool.Exec(ctx, `INSERT INTO transaction_sources
				(budget_id, transaction_id, kind, raw_text, rewards_points) VALUES ($1, $2, 'STATEMENT_LINE', 'x', $3)`,
				s.budgetID, src.txn, src.points)
			require.NoError(t, err)
		}
		page := query(&model.TransactionFilter{})
		require.Equal(t, 3, page.Total, "the join doesn't repeat transactions")
		assert.Equal(t, model.AmountTotals{Inflow: 50000, Outflow: 500, RewardPoints: ptr(12), RewardPointsCount: 1}, *page.Totals)

		page = query(&model.TransactionFilter{PayeeIDs: []uuid.UUID{s.payee2ID}})
		assert.Nil(t, page.Totals.RewardPoints, "no points printed means none, not zero")
	})

	filters := map[string]struct {
		filter *model.TransactionFilter
		want   []uuid.UUID
	}{
		"category":                         {&model.TransactionFilter{CategoryIDs: []uuid.UUID{s.category2}}, []uuid.UUID{salary.ID}},
		"payee":                            {&model.TransactionFilter{PayeeIDs: []uuid.UUID{s.payeeID}}, []uuid.UUID{card.ID, coffee.ID}},
		"tags overlap":                     {&model.TransactionFilter{TagIDs: []uuid.UUID{tag, uuid.New()}}, []uuid.UUID{coffee.ID}},
		"note, case-insensitive substring": {&model.TransactionFilter{Note: ptr("coffee")}, []uuid.UUID{coffee.ID}},
		"date range":                       {&model.TransactionFilter{StartDate: ptr("2026-10-11"), EndDate: ptr("2026-10-11")}, []uuid.UUID{salary.ID}},
		"ascending":                        {&model.TransactionFilter{SortOrder: "ASC"}, []uuid.UUID{coffee.ID, salary.ID, card.ID}},
	}
	for name, tc := range filters {
		t.Run(name, func(t *testing.T) {
			page := query(tc.filter)
			assert.Equal(t, tc.want, ids(page.Data))
			assert.Equal(t, len(tc.want), page.Total, "total uses the same filters as the page")
		})
	}

	t.Run("facets count values, each ignoring its own filter", func(t *testing.T) {
		counts := func(fs []model.TransactionFacet) map[uuid.UUID]int {
			m := map[uuid.UUID]int{}
			for _, f := range fs {
				m[f.ID] = f.Count
			}
			return m
		}

		all, err := repo.GetFacets(ctx, s.budgetID, nil)
		require.NoError(t, err)
		assert.Equal(t, map[uuid.UUID]int{s.payeeID: 2, s.payee2ID: 1}, counts(all.Payees))
		assert.Equal(t, map[uuid.UUID]int{s.accountID: 2, s.account2ID: 1}, counts(all.Accounts))
		assert.Equal(t, 1, counts(all.Tags)[tag])
		assert.Len(t, all.Tags, 2)

		// Picking a payee narrows accounts and tags but keeps every payee on offer.
		byPayee, err := repo.GetFacets(ctx, s.budgetID, &model.TransactionFilter{PayeeIDs: []uuid.UUID{s.payee2ID}})
		require.NoError(t, err)
		assert.Equal(t, map[uuid.UUID]int{s.payeeID: 2, s.payee2ID: 1}, counts(byPayee.Payees))
		assert.Equal(t, map[uuid.UUID]int{s.accountID: 1}, counts(byPayee.Accounts))
		assert.Equal(t, map[uuid.UUID]int{s.category2: 1}, counts(byPayee.Categories))
		assert.Empty(t, byPayee.Tags)
		assert.NotNil(t, byPayee.Tags, "an empty list, not null")

		// Another filter narrows payees.
		byCategory, err := repo.GetFacets(ctx, s.budgetID, &model.TransactionFilter{CategoryIDs: []uuid.UUID{s.category2}})
		require.NoError(t, err)
		assert.Equal(t, map[uuid.UUID]int{s.payee2ID: 1}, counts(byCategory.Payees))
		assert.Len(t, byCategory.Categories, 2, "the category filter doesn't narrow categories")
	})

	t.Run("running balance per account", func(t *testing.T) {
		page := query(&model.TransactionFilter{AccountIDs: []uuid.UUID{s.accountID}, SortOrder: "ASC"})
		require.Equal(t, []uuid.UUID{coffee.ID, salary.ID}, ids(page.Data))
		assert.Equal(t, -200.0, page.Data[0].Balance)
		assert.Equal(t, 49800.0, page.Data[1].Balance)
	})

	t.Run("bad cursor", func(t *testing.T) {
		_, err := repo.GetAllNormalized(ctx, s.budgetID, &model.TransactionFilter{CursorString: "%%%not-base64"})
		assert.Error(t, err)
	})
}

// Rows written in one database transaction share now(), so (date, updated_at)
// ties are normal: both legs of a transfer, a bulk import, the demo seed.
// Paging must still visit every row exactly once, in both directions.
func TestTransactionRepo_GetAllNormalizedPagesThroughTiesWithoutGapsOrRepeats(t *testing.T) {
	pool, repo, s := setup(t)
	ctx := context.Background()

	var want []uuid.UUID
	require.NoError(t, NewDBTxn(pool).Do(ctx, func(ctx context.Context) error {
		for i := 0; i < 7; i++ {
			created, err := repo.Create(ctx, newTxn(s, "2026-10-12", float64(-i-1)))
			if err != nil {
				return err
			}
			want = append(want, created[0].ID)
		}
		return nil
	}))
	mustCreate(t, repo, newTxn(s, "2026-10-13", -100))
	mustCreate(t, repo, newTxn(s, "2026-10-11", -100))

	for _, order := range []string{"DESC", "ASC"} {
		t.Run(order, func(t *testing.T) {
			filter := &model.TransactionFilter{SortOrder: order, Limit: 2}
			var forward [][]uuid.UUID
			seen := map[uuid.UUID]int{}
			for page := 0; page < 20; page++ {
				res, err := repo.GetAllNormalized(ctx, s.budgetID, filter)
				require.NoError(t, err)
				assert.Equal(t, 9, res.Total)
				forward = append(forward, ids(res.Data))
				for _, id := range ids(res.Data) {
					seen[id]++
				}
				if res.Pagination.NextCursor == "" {
					break
				}
				filter = &model.TransactionFilter{SortOrder: order, Limit: 2, CursorString: res.Pagination.NextCursor}
			}
			assert.Len(t, seen, 9, "every row is visited")
			for id, n := range seen {
				assert.Equal(t, 1, n, "row %s visited %d times", id, n)
			}
			for _, id := range want {
				assert.Contains(t, seen, id)
			}

			// walk back from the last page using prev cursors
			last := len(forward) - 1
			res, err := repo.GetAllNormalized(ctx, s.budgetID, &model.TransactionFilter{SortOrder: order, Limit: 2})
			require.NoError(t, err)
			for i := 0; i < last; i++ {
				res, err = repo.GetAllNormalized(ctx, s.budgetID, &model.TransactionFilter{
					SortOrder: order, Limit: 2, CursorString: res.Pagination.NextCursor,
				})
				require.NoError(t, err)
			}
			for i := last; i > 0; i-- {
				require.NotEmpty(t, res.Pagination.PrevCursor, "page %d has a previous page", i)
				res, err = repo.GetAllNormalized(ctx, s.budgetID, &model.TransactionFilter{
					SortOrder: order, Limit: 2, CursorString: res.Pagination.PrevCursor,
				})
				require.NoError(t, err)
				assert.Equal(t, forward[i-1], ids(res.Data), "going back lands on page %d", i-1)
			}
		})
	}
}

// The running balance of an account-filtered list must be the account's balance
// at that row (the sum of every earlier row, ordered by date, updated_at, id),
// whichever page the row lands on, in either sort order, walking either way.
func TestTransactionRepo_GetAllNormalizedRunningBalanceIsStableAcrossPages(t *testing.T) {
	pool, repo, s := setup(t)
	ctx := context.Background()

	mustCreate(t, repo, newTxn(s, "2026-10-01", 1000))
	// Three rows in one database transaction: same date, same updated_at. They
	// are inserted in descending id order, so anything that does not break ties
	// by id (physical order, say) disagrees with the expected order every time.
	tied := []uuid.UUID{uuid.New(), uuid.New(), uuid.New()}
	sort.Slice(tied, func(i, j int) bool { return tied[i].String() > tied[j].String() })
	tx, err := pool.Begin(ctx)
	require.NoError(t, err)
	for i, id := range tied {
		mustExec(t, tx, `INSERT INTO transactions (id, budget_id, date, account_id, amount)
			VALUES ($1, $2, '2026-10-05', $3, $4)`, id, s.budgetID, s.accountID, float64(-10*(i+1)))
	}
	require.NoError(t, tx.Commit(ctx))
	mustCreate(t, repo, newTxn(s, "2026-10-08", -100))
	mustCreate(t, repo, newTxn(s, "2026-10-09", 500))
	other := newTxn(s, "2026-10-06", -7777) // another account: excluded from the balance
	other.AccountID = &s.account2ID
	mustCreate(t, repo, other)

	want := map[uuid.UUID]float64{}
	rows, err := pool.Query(ctx, `SELECT id, amount::float8 FROM transactions
		WHERE budget_id = $1 AND account_id = $2 AND deleted = FALSE
		ORDER BY date, updated_at, id`, s.budgetID, s.accountID)
	require.NoError(t, err)
	running := 0.0
	for rows.Next() {
		var id uuid.UUID
		var amount float64
		require.NoError(t, rows.Scan(&id, &amount))
		running += amount
		want[id] = running
	}
	require.NoError(t, rows.Err())
	require.Len(t, want, 6)

	check := func(t *testing.T, label string, page model.PaginatedResponse[model.Transaction]) {
		t.Helper()
		for _, txn := range page.Data {
			assert.InDelta(t, want[txn.ID], txn.Balance, 0.001, "%s: balance of row %s", label, txn.ID)
		}
	}
	for _, order := range []string{"DESC", "ASC"} {
		t.Run(order, func(t *testing.T) {
			filter := func(cursor string) *model.TransactionFilter {
				return &model.TransactionFilter{AccountIDs: []uuid.UUID{s.accountID}, SortOrder: order, Limit: 2, CursorString: cursor}
			}
			var pages []model.PaginatedResponse[model.Transaction]
			page, err := repo.GetAllNormalized(ctx, s.budgetID, filter(""))
			require.NoError(t, err)
			pages = append(pages, page)
			check(t, "page 0", page)
			for i := 1; page.Pagination.NextCursor != "" && i < 10; i++ {
				page, err = repo.GetAllNormalized(ctx, s.budgetID, filter(page.Pagination.NextCursor))
				require.NoError(t, err)
				pages = append(pages, page)
				check(t, fmt.Sprintf("forward page %d", i), page)
			}
			for i := len(pages) - 1; i > 0; i-- {
				page, err = repo.GetAllNormalized(ctx, s.budgetID, filter(pages[i].Pagination.PrevCursor))
				require.NoError(t, err)
				check(t, fmt.Sprintf("back to page %d", i-1), page)
			}
		})
	}
}

func TestTransactionRepo_GetAllNormalizedPageSize(t *testing.T) {
	pool, repo, s := setup(t)
	ctx := context.Background()
	rows := make([][]any, 105)
	for i := range rows {
		rows[i] = []any{s.budgetID, fmt.Sprintf("2026-%02d-%02d", 1+i/28, 1+i%28), s.accountID, -1.0}
	}
	_, err := NewBulkInserter(pool).BulkInsert(ctx, "transactions", []string{"budget_id", "date", "account_id", "amount"}, rows)
	require.NoError(t, err)

	tests := []struct {
		limit    uint64
		wantRows int
	}{
		{0, 30},     // unset: default page
		{7, 7},      // honoured
		{100, 100},  // the cap itself
		{101, 100},  // capped
		{5000, 100}, // capped
	}
	for _, tt := range tests {
		page, err := repo.GetAllNormalized(ctx, s.budgetID, &model.TransactionFilter{Limit: tt.limit})
		require.NoError(t, err)
		assert.Len(t, page.Data, tt.wantRows, "limit %d", tt.limit)
		assert.Equal(t, 105, page.Total)
		assert.NotEmpty(t, page.Pagination.NextCursor, "limit %d leaves rows for a next page", tt.limit)
	}
}
