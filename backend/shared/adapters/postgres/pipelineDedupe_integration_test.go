package postgres

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTransactionSourceRepo_FindCrossChannel(t *testing.T) {
	pool, repo, s := setup(t)
	ctx := context.Background()
	sources := NewTransactionSourceRepository(pool)
	ist := time.FixedZone("IST", 5*3600+1800)
	on := time.Date(2026, 11, 10, 0, 0, 0, 0, ist)
	at := time.Date(2026, 11, 10, 20, 41, 11, 0, ist)

	create := func(amount float64, account uuid.UUID, hash string) model.Transaction {
		t.Helper()
		in := newTxn(s, "2026-11-10", amount)
		in.AccountID, in.DedupeHash = &account, &hash
		txn, created, err := repo.CreateDeduped(ctx, in)
		require.NoError(t, err)
		require.True(t, created)
		return *txn
	}
	record := func(txn model.Transaction, kind, text string) {
		t.Helper()
		_, err := sources.RecordFromPipeline(ctx, s.budgetID, txn.ID, model.MessageSource{
			Kind: kind, Text: text, Channel: "CARD", Merchant: "POLICYBAZAAR COM", Amount: "7532.00", Ref: "RRN1",
			OccurredOn: &on, OccurredAt: &at,
		})
		require.NoError(t, err)
	}
	query := func(kind, text string) []model.SourceMatchCandidate {
		t.Helper()
		found, err := sources.FindCrossChannel(ctx, model.SourceMatchQuery{
			BudgetID: s.budgetID, AccountID: s.accountID, Amount: -7532, Kind: kind, On: on, Text: text,
		})
		require.NoError(t, err)
		return found
	}

	email := create(-7532, s.accountID, "cc-email")
	record(email, "EMAIL", "the email")
	create(-7532, s.account2ID, "cc-other-account")
	create(-100, s.accountID, "cc-other-amount")

	found := query("SMS", "the sms")
	require.Len(t, found, 1)
	assert.Equal(t, email.ID, found[0].TransactionID)
	require.NotNil(t, found[0].OccurredAt)
	assert.True(t, found[0].OccurredAt.Equal(at))
	assert.Equal(t, "EMAIL", found[0].Kind)
	assert.Equal(t, "2026-11-10", found[0].Date)
	assert.Equal(t, "RRN1", found[0].Ref)
	assert.Equal(t, "Blue Tokai", found[0].PayeeName)

	assert.Empty(t, query("EMAIL", "another email"), "an email doesn't match an email")

	// Once the SMS is attached, a different SMS can't join, but the same one
	// (a retried job) still finds it.
	record(email, "SMS", "the sms")
	assert.Empty(t, query("SMS", "a different sms"))
	assert.Len(t, query("SMS", "the sms"), 1)

	_, err := pool.Exec(ctx, `UPDATE transactions SET deleted = TRUE WHERE id = $1`, email.ID)
	require.NoError(t, err)
	assert.Empty(t, query("SMS", "the sms"), "a deleted transaction isn't matched")
}

func TestTransactionRepo_LockForDedupeSerializes(t *testing.T) {
	pool, repo, s := setup(t)
	ctx := context.Background()
	txn := NewDBTxn(pool)

	held := make(chan struct{})
	release := make(chan struct{})
	var second time.Time
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_ = txn.Do(ctx, func(ctx context.Context) error {
			require.NoError(t, repo.LockForDedupe(ctx, s.budgetID, s.accountID, -7532))
			close(held)
			<-release
			return nil
		})
	}()
	<-held
	start := time.Now()
	go func() {
		defer wg.Done()
		_ = txn.Do(ctx, func(ctx context.Context) error {
			require.NoError(t, repo.LockForDedupe(ctx, s.budgetID, s.accountID, -7532))
			second = time.Now()
			return nil
		})
	}()
	time.Sleep(300 * time.Millisecond)
	close(release)
	wg.Wait()
	assert.GreaterOrEqual(t, second.Sub(start), 250*time.Millisecond, "the second lock waited for the first")
}

func TestCipherPredictionRepo_LearningReviewAndDelete(t *testing.T) {
	pool, repo, s := setup(t)
	ctx := context.Background()
	predictions := NewCipherPredictionRepository(pool)
	txn := mustCreate(t, repo, newTxn(s, "2026-11-10", -7532))
	_, err := predictions.Create(ctx, model.CipherPredictionRecord{
		BudgetID: s.budgetID, TransactionID: txn.ID, Source: model.PredictionSourceLLM,
	})
	require.NoError(t, err)

	first, err := predictions.ClaimLearning(ctx, s.budgetID, txn.ID)
	require.NoError(t, err)
	again, err := predictions.ClaimLearning(ctx, s.budgetID, txn.ID)
	require.NoError(t, err)
	assert.True(t, first)
	assert.False(t, again, "learned once")

	reviewedAt := func() *time.Time {
		t.Helper()
		var at *time.Time
		require.NoError(t, pool.QueryRow(ctx, `SELECT reviewed_at FROM cipher_predictions WHERE transaction_id = $1`, txn.ID).Scan(&at))
		return at
	}
	require.NoError(t, predictions.MarkReviewed(ctx, s.budgetID, txn.ID))
	reviewed := reviewedAt()
	require.NotNil(t, reviewed)
	require.NoError(t, predictions.MarkReviewed(ctx, s.budgetID, txn.ID))
	assert.True(t, reviewedAt().Equal(*reviewed), "the first review time stays")

	require.NoError(t, predictions.MarkReviewed(ctx, s.budgetID, uuid.New()), "no prediction is no error")

	require.NoError(t, predictions.DeleteByTransactionID(ctx, s.budgetID, txn.ID))
	var deleted bool
	require.NoError(t, pool.QueryRow(ctx, `SELECT deleted FROM cipher_predictions WHERE transaction_id = $1`, txn.ID).Scan(&deleted))
	assert.True(t, deleted)
}

func TestCipherPredictionRepo_CorrectionIsAReview(t *testing.T) {
	pool, repo, s := setup(t)
	ctx := context.Background()
	predictions := NewCipherPredictionRepository(pool)
	txn := mustCreate(t, repo, newTxn(s, "2026-11-10", -7532))
	_, err := predictions.Create(ctx, model.CipherPredictionRecord{
		BudgetID: s.budgetID, TransactionID: txn.ID, Source: model.PredictionSourceLLM,
	})
	require.NoError(t, err)

	require.NoError(t, predictions.MarkUserCorrected(ctx, s.budgetID, txn.ID, &s.payeeID, &s.category2))
	var corrected bool
	var reviewed *time.Time
	require.NoError(t, pool.QueryRow(ctx,
		`SELECT has_user_corrected, reviewed_at FROM cipher_predictions WHERE transaction_id = $1`, txn.ID,
	).Scan(&corrected, &reviewed))
	assert.True(t, corrected)
	assert.NotNil(t, reviewed)
}

func TestCounterpartyAliasRepo_FindMatchSaysWhoMadeIt(t *testing.T) {
	pool, _, s := setup(t)
	ctx := context.Background()
	aliases := NewCounterpartyAliasRepository(pool)
	require.NoError(t, aliases.Learn(ctx, model.CounterpartyAliasLearn{
		BudgetID: s.budgetID, Channel: "CARD", Merchant: "POLICYBAZAAR COM", PayeeID: s.payeeID, CategoryID: &s.categoryID,
	}))
	m, err := aliases.FindMatch(ctx, s.budgetID, "CARD", "POLICYBAZAAR COM")
	require.NoError(t, err)
	require.NotNil(t, m)
	assert.Equal(t, "AUTO_LEARNED", m.Source)

	require.NoError(t, aliases.Confirm(ctx, model.CounterpartyAliasConfirm{
		BudgetID: s.budgetID, Channel: "CARD", Merchant: "POLICYBAZAAR COM", PayeeID: s.payeeID, CategoryID: &s.categoryID,
	}))
	m, err = aliases.FindMatch(ctx, s.budgetID, "CARD", "POLICYBAZAAR COM")
	require.NoError(t, err)
	assert.Equal(t, "MANUAL", m.Source)
}

func TestTransactionSourceRepo_FindUnsourced(t *testing.T) {
	pool, repo, s := setup(t)
	ctx := context.Background()
	sources := NewTransactionSourceRepository(pool)
	on := time.Date(2026, 10, 18, 0, 0, 0, 0, time.UTC)
	query := func(amount float64) []model.UnsourcedMatch {
		t.Helper()
		found, err := sources.FindUnsourced(ctx, model.SourceMatchQuery{
			BudgetID: s.budgetID, AccountID: s.accountID, Amount: amount, On: on,
		}, 2)
		require.NoError(t, err)
		return found
	}

	byHand := mustCreate(t, repo, newTxn(s, "2026-10-20", -1426.76)) // two days later: in
	nearer := mustCreate(t, repo, newTxn(s, "2026-10-17", -1426.76)) // one day earlier: in, first
	mustCreate(t, repo, newTxn(s, "2026-10-21", -1426.76))           // three days later: out
	mustCreate(t, repo, newTxn(s, "2026-10-18", -100))               // another amount: out
	other := newTxn(s, "2026-10-18", -1426.76)
	other.AccountID = &s.account2ID
	mustCreate(t, repo, other) // another account: out
	gone := mustCreate(t, repo, newTxn(s, "2026-10-18", -1426.76))
	require.NoError(t, repo.DeleteById(ctx, s.budgetID, gone.ID)) // deleted: out
	fromEmail := mustCreate(t, repo, newTxn(s, "2026-10-18", -1426.76))
	_, err := sources.RecordFromPipeline(ctx, s.budgetID, fromEmail.ID, model.MessageSource{
		Kind: "EMAIL", Text: "the email", Amount: "1426.76", OccurredOn: &on,
	})
	require.NoError(t, err) // an email made it: the email checks cover it

	found := query(-1426.76)
	require.Len(t, found, 2)
	assert.Equal(t, nearer.ID, found[0].TransactionID)
	assert.Equal(t, "2026-10-17", found[0].Date)
	assert.Equal(t, byHand.ID, found[1].TransactionID)
	assert.NotEmpty(t, found[0].PayeeName)

	assert.Empty(t, query(-55))
}

// A bill for 499.60 is paid as 500. Only a bill's payment gets that rupee:
// 499.60 and 500 typed by hand are two payments.
func TestBillAndRoundedPayment(t *testing.T) {
	pool, repo, s := setup(t)
	ctx := context.Background()
	on := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	query := func(amount float64) []model.UnsourcedMatch {
		t.Helper()
		found, err := NewTransactionSourceRepository(pool).FindUnsourced(ctx, model.SourceMatchQuery{
			BudgetID: s.budgetID, AccountID: s.accountID, Amount: amount, On: on,
		}, 2)
		require.NoError(t, err)
		return found
	}
	bill := mustCreate(t, repo, newTxn(s, "2026-12-18", -499.60))
	require.Empty(t, query(-500))

	_, err := pool.Exec(ctx, `WITH u AS (INSERT INTO auth_users (id) VALUES (gen_random_uuid()) RETURNING id)
		INSERT INTO receipt_uploads (budget_id, account_id, uploaded_by, mime_type, size_bytes, storage_path, content_hash, transaction_id)
		SELECT $1, $2, id, 'image/jpeg', 1, 'x', 'x', $3 FROM u`, s.budgetID, s.accountID, bill.ID)
	require.NoError(t, err)
	found := query(-500)
	require.Len(t, found, 1)
	assert.Equal(t, bill.ID, found[0].TransactionID)
	assert.InDelta(t, -499.60, found[0].Amount, 0.001)
	assert.Len(t, query(-500.60), 1)
	assert.Empty(t, query(-500.61))
	assert.Empty(t, query(500))

	exact := mustCreate(t, repo, newTxn(s, "2026-12-19", -500))
	assert.Equal(t, exact.ID, query(-500)[0].TransactionID)

	// Review kept the bill and attached the email. A later SMS should
	// compare with that email's exact amount, not the bill's printed total.
	sources := NewTransactionSourceRepository(pool)
	_, err = sources.RecordFromPipeline(ctx, s.budgetID, bill.ID, model.MessageSource{
		Kind: "EMAIL", Text: "rounded payment", Amount: "500", Direction: "DEBIT", OccurredOn: &on,
	})
	require.NoError(t, err)
	require.Len(t, query(-500), 1)
	q := model.SourceMatchQuery{BudgetID: s.budgetID, AccountID: s.accountID, Amount: -500, Kind: "SMS", On: on}
	matches, err := sources.FindCrossChannel(ctx, q)
	require.NoError(t, err)
	require.Len(t, matches, 1)
	assert.Equal(t, bill.ID, matches[0].TransactionID)
	q.Amount = -499
	matches, err = sources.FindCrossChannel(ctx, q)
	require.NoError(t, err)
	require.Empty(t, matches)

	// Arriving together, the two wait for each other.
	require.NoError(t, NewDBTxn(pool).Do(ctx, func(held context.Context) error {
		require.NoError(t, repo.LockForDedupe(held, s.budgetID, s.accountID, -499.60))
		for amount, free := range map[float64]bool{-500: false, -499: false, -502: true} {
			waiting, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
			err := NewDBTxn(pool).Do(waiting, func(ctx context.Context) error {
				return repo.LockForDedupe(ctx, s.budgetID, s.accountID, amount)
			})
			cancel()
			assert.Equal(t, free, err == nil, "lock for %v: %v", amount, err)
		}
		return nil
	}))
}

func TestTransactionSourceRepo_PastUPIPayments(t *testing.T) {
	pool, repo, s := setup(t)
	ctx := context.Background()
	sources := NewTransactionSourceRepository(pool)

	add := func(date string, amount float64, status model.TransactionStatus, channel string) model.Transaction {
		t.Helper()
		in := newTxn(s, date, amount)
		in.Status = status
		txn := mustCreate(t, repo, in)
		_, err := sources.RecordFromPipeline(ctx, s.budgetID, txn.ID, model.MessageSource{
			Kind: "SMS", Text: date, Channel: channel, Merchant: "SURESH KUMAR",
		})
		require.NoError(t, err)
		return txn
	}
	older := add("2026-11-01", -100, model.TransactionStatusManual, "UPI")
	newer := add("2026-11-10", -300, model.TransactionStatusApproved, "UPI")
	add("2026-11-10", -200, model.TransactionStatusUnapproved, "UPI") // nobody confirmed it
	add("2026-11-10", -200, model.TransactionStatusApproved, "CARD")
	add("2026-11-10", 200, model.TransactionStatusApproved, "UPI") // money in
	add("2026-11-10", -301, model.TransactionStatusApproved, "UPI")
	add("2026-01-10", -200, model.TransactionStatusApproved, "UPI") // too old

	found, err := sources.PastUPIPayments(ctx, model.PastPaymentQuery{
		BudgetID: s.budgetID, MinAmount: 100, MaxAmount: 300, Since: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC),
	})
	require.NoError(t, err)
	require.Len(t, found, 2)
	assert.Equal(t, newer.ID, found[0].TransactionID)
	assert.Equal(t, older.ID, found[1].TransactionID)
	assert.Equal(t, 300.0, found[0].Amount)
	assert.Equal(t, "SURESH KUMAR", found[0].Merchant)
	assert.Equal(t, "Blue Tokai", found[0].PayeeName)
	assert.NotEmpty(t, found[0].CategoryName)
}
