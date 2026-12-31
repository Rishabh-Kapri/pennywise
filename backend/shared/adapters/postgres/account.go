package postgres

import (
	"context"
	"errors"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type accountRepo struct {
	BaseRepository
}

// accountColumns leaves out Balance and Value, which are computed.
const accountColumns = `id, name, budget_id, transfer_payee_id, type,
	COALESCE(bank, '') AS bank, COALESCE(suffix, '') AS suffix, closed, created_at, updated_at,
	budget_start_date::text, budget_opening_balance`

func NewAccountRepository(pool *pgxpool.Pool) repository.AccountRepository {
	return &accountRepo{BaseRepository: NewBaseRepository(pool)}
}

func (r *accountRepo) GetAll(ctx context.Context, budgetId uuid.UUID) ([]model.Account, error) {
	return queryList(ctx, r, byName[model.Account], `
		SELECT `+accountColumns+`,
		  account_balance_at(budget_id, id, 'infinity') AS balance,
		  account_balance_at(budget_id, id, 'infinity')
		    + (SELECT SUM(g.amount) FROM asset_revaluations g WHERE g.account_id = accounts.id) AS value
		FROM accounts
		WHERE budget_id = $1 AND deleted = FALSE`, budgetId)
}

func (r *accountRepo) HeldOn(ctx context.Context, budgetId uuid.UUID, day string) (map[uuid.UUID]float64, error) {
	return queryValue[map[uuid.UUID]float64](ctx, r, `
		SELECT COALESCE(jsonb_object_agg(a.id, account_balance_at(a.budget_id, a.id, $2::text::date)
		  + COALESCE((SELECT SUM(g.amount) FROM asset_revaluations g WHERE g.account_id = a.id AND g.date <= $2), 0)), '{}')
		FROM accounts a
		WHERE a.budget_id = $1 AND a.deleted = FALSE`, budgetId, day)
}

func (r *accountRepo) GetById(ctx context.Context, budgetId uuid.UUID, accountId uuid.UUID) (*model.Account, error) {
	return queryOne(ctx, r, byName[model.Account], `
		  SELECT `+accountColumns+`
		  FROM accounts
		  WHERE id = $1 AND budget_id = $2 AND deleted = FALSE
		`, accountId, budgetId)
}

// GetBySuffix returns the one open account with this suffix. None, or more
// than one, is ErrNotFound: guessing between two cards would file a payment
// on the wrong one.
func (r *accountRepo) GetBySuffix(ctx context.Context, budgetId uuid.UUID, suffix string) (*model.Account, error) {
	found, err := queryAll(ctx, r, byName[model.Account], `
		SELECT `+accountColumns+`
		FROM accounts
		WHERE budget_id = $1 AND deleted = FALSE AND closed = FALSE AND suffix = $2
		LIMIT 2`,
		budgetId, suffix)
	if err != nil {
		return nil, err
	}
	if len(found) > 1 {
		logger.Logger(ctx).Warn("account suffix is ambiguous", "budgetId", budgetId, "suffix", suffix)
	}
	if len(found) != 1 {
		return nil, errNoRows
	}
	return &found[0], nil
}

func (r *accountRepo) Search(ctx context.Context, budgetId uuid.UUID, query string) ([]model.Account, error) {
	return queryList(ctx, r, byName[model.Account], `
		SELECT `+accountColumns+`, account_balance_at(budget_id, id, 'infinity') AS balance
		FROM accounts
		WHERE budget_id = $1 AND deleted = FALSE AND name LIKE $2`, budgetId, "%"+query+"%")
}

func (r *accountRepo) Create(ctx context.Context, account model.Account) (*model.Account, error) {
	if account.ID == uuid.Nil {
		account.ID = uuid.New()
	}
	created, err := queryOne(ctx, r, byName[model.Account], `
		INSERT INTO accounts (
		  name, type, bank, suffix, budget_id, budget_start_date,budget_opening_balance, closed, deleted, created_at, updated_at, id
		 ) VALUES ($1, $2, NULLIF($3, ''), NULLIF($4, ''), $5, $6::text::date,$7, FALSE, FALSE, NOW(), NOW(), $8)
 ON CONFLICT (id) DO NOTHING
		 RETURNING id, name, type, COALESCE(bank, '') AS bank, COALESCE(suffix, '') AS suffix, budget_id`,
		account.Name, account.Type, account.Bank, account.Suffix, account.BudgetID, account.BudgetStartDate, account.BudgetOpeningBalance, account.ID,
	)
	if err != nil {
		return nil, err
	}
	created.BudgetStartDate, created.BudgetOpeningBalance = account.BudgetStartDate, account.BudgetOpeningBalance
	if account.BudgetOpeningBalance != nil {
		created.Balance = *account.BudgetOpeningBalance
	}
	return created, nil
}

// LockClosed implements [repository.AccountRepository]. FOR SHARE, because
// payments to one account mustn't wait for each other, only for its closing.
func (r *accountRepo) LockClosed(ctx context.Context, budgetId uuid.UUID, accountIds []uuid.UUID) ([]model.Account, error) {
	return queryList(ctx, r, byName[model.Account], `
		WITH locked AS (
		  SELECT id, name, closed FROM accounts
		  WHERE budget_id = $1 AND id = ANY($2::uuid[]) AND deleted = FALSE
		  ORDER BY id
		  FOR SHARE
		)
		SELECT id, name, closed FROM locked WHERE closed ORDER BY name`, budgetId, accountIds)
}

func (r *accountRepo) Update(ctx context.Context, budgetId uuid.UUID, id uuid.UUID, account model.Account) (*model.Account, error) {
	// A statement sees only what was committed when it began, so wait for
	// payments being saved to the account (LockClosed) before the one below adds
	// up its balance.
	if account.Closed {
		if err := r.exec(ctx, `SELECT id FROM accounts WHERE id = $1 AND budget_id = $2 FOR NO KEY UPDATE`, id, budgetId); err != nil {
			return nil, err
		}
	}
	updated, err := queryOne(ctx, r, byName[model.Account], `
		UPDATE accounts a SET
		   name = $1,
		   bank = NULLIF($2, ''),
		   suffix = NULLIF($3, ''),
		   closed = $4,
		   updated_at = NOW()
		 WHERE id = $5 AND budget_id = $6 AND deleted = FALSE
		   -- A settled loan reopens under Loans, which restores its balance and link.
		   AND ($4 OR NOT EXISTS (SELECT 1 FROM loan_settlements s WHERE s.account_id = a.id))
		   -- An account closes only once it's empty and nothing recurring
		   -- still posts to it, or its money would drop out of view.
		   AND (NOT $4 OR a.closed OR (
		     account_balance_at(a.budget_id,a.id,'infinity')
		       + COALESCE((SELECT SUM(g.amount) FROM asset_revaluations g WHERE g.account_id = a.id), 0) = 0
		     AND NOT EXISTS (SELECT 1 FROM recurring_transactions r
		                     WHERE r.budget_id = a.budget_id AND r.deleted = FALSE AND r.paused = FALSE
		                       AND (r.end_date IS NULL OR r.next_date <= r.end_date)
		                       AND (r.account_id = a.id OR r.payee_id = a.transfer_payee_id))))
		 RETURNING `+accountColumns,
		account.Name, account.Bank, account.Suffix, account.Closed, id, budgetId,
	)
	if errors.Is(err, repository.ErrNotFound) {
		exists, existsErr := queryValue[bool](ctx, r,
			`SELECT EXISTS (SELECT 1 FROM accounts WHERE id = $1 AND budget_id = $2 AND deleted = FALSE)`,
			id, budgetId)
		if existsErr != nil {
			return nil, existsErr
		}
		if exists {
			return nil, repository.ErrInUse
		}
	}
	return updated, err
}

func (r *accountRepo) UpdateTransferPayee(ctx context.Context, accountId uuid.UUID, payeeId uuid.UUID) error {
	return r.exec(ctx, `UPDATE accounts SET transfer_payee_id = $1 WHERE id = $2`, payeeId, accountId)
}
