package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRefreshSessions_RotateOnlyFromTheCurrentHash(t *testing.T) {
	ctx := context.Background()
	repo := NewAuthRepository(testPool(t))
	userID := newAuthUser(t, ctx)

	s := &model.RefreshSession{ID: uuid.New(), UserID: userID, TokenHash: "h1", ExpiresAt: time.Now().Add(time.Hour)}
	require.NoError(t, repo.CreateRefreshSession(ctx, s))

	ok, err := repo.RotateRefreshSession(ctx, s.ID, "h1", "h2", time.Now().Add(2*time.Hour))
	require.NoError(t, err)
	assert.True(t, ok)
	ok, err = repo.RotateRefreshSession(ctx, s.ID, "h1", "h3", time.Now().Add(2*time.Hour))
	require.NoError(t, err)
	assert.False(t, ok, "a second rotation from the same token loses")

	got, err := repo.GetRefreshSession(ctx, s.ID)
	require.NoError(t, err)
	assert.Equal(t, "h2", got.TokenHash)
	require.NotNil(t, got.PreviousHash)
	assert.Equal(t, "h1", *got.PreviousHash)

	expired := &model.RefreshSession{ID: uuid.New(), UserID: userID, TokenHash: "old", ExpiresAt: time.Now().Add(-time.Hour)}
	require.NoError(t, repo.CreateRefreshSession(ctx, expired))
	ok, err = repo.RotateRefreshSession(ctx, expired.ID, "old", "new", time.Now().Add(time.Hour))
	require.NoError(t, err)
	require.False(t, ok, "an expired session cannot be revived")
	other := &model.RefreshSession{ID: uuid.New(), UserID: userID, TokenHash: "o1", ExpiresAt: time.Now().Add(time.Hour)}
	require.NoError(t, repo.CreateRefreshSession(ctx, other))
	require.NoError(t, repo.RevokeRefreshSession(ctx, s.ID))
	ok, err = repo.RotateRefreshSession(ctx, s.ID, "h2", "h4", time.Now().Add(time.Hour))
	require.NoError(t, err)
	assert.False(t, ok, "a revoked session doesn't rotate")
	got, err = repo.GetRefreshSession(ctx, other.ID)
	require.NoError(t, err)
	assert.Nil(t, got.RevokedAt, "revoking one session leaves the others")

	require.NoError(t, repo.RevokeUserRefreshSessions(ctx, userID))
	got, err = repo.GetRefreshSession(ctx, other.ID)
	require.NoError(t, err)
	assert.NotNil(t, got.RevokedAt)

	_, err = repo.GetRefreshSession(ctx, uuid.New())
	assert.ErrorIs(t, err, repository.ErrNotFound)
}

func TestStatementImport_UpdateSectionsChecksVersion(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	repo := NewStatementImportRepository(pool)

	userID, budgetID, importID := newAuthUser(t, ctx), uuid.New(), uuid.New()
	_, err := pool.Exec(ctx, `INSERT INTO budgets (id, user_id, name) VALUES ($1, $2, 'B')`, budgetID, userID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO statement_imports (id, budget_id, file_name, file_hash) VALUES ($1, $2, 's.pdf', 'h')`, importID, budgetID)
	require.NoError(t, err)

	a, err := repo.GetByID(ctx, budgetID, importID)
	require.NoError(t, err)
	b, err := repo.GetByID(ctx, budgetID, importID)
	require.NoError(t, err)

	require.NoError(t, repo.UpdateSections(ctx, budgetID, importID, a.Version, []model.StatementSection{{}}))
	err = repo.UpdateSections(ctx, budgetID, importID, b.Version, []model.StatementSection{})
	assert.True(t, errors.Is(err, repository.ErrStale), "the second edit over the same version is refused: %v", err)

	now, err := repo.GetByID(ctx, budgetID, importID)
	require.NoError(t, err)
	assert.Equal(t, a.Version+1, now.Version)
	assert.Len(t, now.Sections, 1, "the first edit stands")

	err = repo.UpdateSections(ctx, budgetID, uuid.New(), 1, nil)
	assert.ErrorIs(t, err, repository.ErrNotFound)
}

func TestInboundMessage_DeletedTransactionsAreLeftOut(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	repo := NewInboundMessageRepository(pool)

	userID, budgetID, accountID := newAuthUser(t, ctx), uuid.New(), uuid.New()
	live, gone := uuid.New(), uuid.New()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO budgets (id, user_id, name) VALUES ($1, $2, 'B')`, []any{budgetID, userID}},
		{`INSERT INTO accounts (id, budget_id, name, type) VALUES ($1, $2, 'Card', 'creditCard')`, []any{accountID, budgetID}},
		{`INSERT INTO transactions (id, budget_id, account_id, amount, date) VALUES ($1, $2, $3, -1, '2026-01-01')`, []any{live, budgetID, accountID}},
		{`INSERT INTO transactions (id, budget_id, account_id, amount, date, deleted) VALUES ($1, $2, $3, -2, '2026-01-01', TRUE)`, []any{gone, budgetID, accountID}},
	} {
		_, err := pool.Exec(ctx, q.sql, q.args...)
		require.NoError(t, err)
	}
	var id uuid.UUID
	require.NoError(t, pool.QueryRow(ctx, `
		INSERT INTO inbound_messages (budget_id, source, provider, external_id, status, outcome, transaction_ids, report_job_id, reported_at)
		VALUES ($1, 'email', 'gmail', 'x1', 'done', 'transaction_created', $2, gen_random_uuid(), now()) RETURNING id`,
		budgetID, []uuid.UUID{gone, live}).Scan(&id))

	m, err := repo.GetByID(ctx, budgetID, id)
	require.NoError(t, err)
	assert.Equal(t, []uuid.UUID{live}, m.TransactionIDs)
}

func TestLoanMetadata_StaysInItsBudget(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	repo := NewLoanMetadataRepository(pool)

	userID := newAuthUser(t, ctx)
	mine, theirs, loanAcc, checking := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO budgets (id, user_id, name) VALUES ($1, $2, 'Mine'), ($3, $2, 'Theirs')`, []any{mine, userID, theirs}},
		{`INSERT INTO accounts (id, budget_id, name, type) VALUES ($1, $2, 'Home loan', 'mortgage')`, []any{loanAcc, theirs}},
		{`INSERT INTO accounts (id, budget_id, name, type) VALUES ($1, $2, 'Bank', 'checking')`, []any{checking, mine}},
	} {
		_, err := pool.Exec(ctx, q.sql, q.args...)
		require.NoError(t, err)
	}
	loan := model.LoanMetadata{AccountID: loanAcc, InterestRate: 8.5, OriginalBalance: 100000}

	_, err := repo.Create(ctx, mine, loan)
	assert.ErrorIs(t, err, repository.ErrNotFound, "another budget's account")
	_, err = repo.Create(ctx, mine, model.LoanMetadata{AccountID: checking})
	assert.ErrorIs(t, err, repository.ErrNotFound, "not a loan account")

	_, err = repo.Create(ctx, theirs, loan)
	require.NoError(t, err)
	_, err = repo.GetByAccountId(ctx, mine, loanAcc)
	assert.ErrorIs(t, err, repository.ErrNotFound)
	_, err = repo.Update(ctx, mine, loanAcc, loan)
	assert.ErrorIs(t, err, repository.ErrNotFound)
	assert.ErrorIs(t, repo.Delete(ctx, mine, loanAcc), repository.ErrNotFound)
	_, err = repo.GetByAccountId(ctx, theirs, loanAcc)
	assert.NoError(t, err, "still there for its own budget")
}
