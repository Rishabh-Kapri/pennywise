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

func NewAccountRepository(pool *pgxpool.Pool) repository.AccountRepository {
	return &accountRepo{BaseRepository: NewBaseRepository(pool)}
}

func (r *accountRepo) GetAll(ctx context.Context, budgetId uuid.UUID) ([]model.Account, error) {
	rows, err := r.Executor(ctx).Query(
		ctx, `
		SELECT 
		  accounts.id,
		  accounts.name,
		  accounts.budget_id,
		  accounts.transfer_payee_id,
		  accounts.type,
		  COALESCE(accounts.bank, ''),
		  COALESCE(accounts.suffix, ''),
		  accounts.closed,
		  accounts.created_at,
		  accounts.updated_at,
		  account_balance_at(accounts.budget_id,accounts.id,'infinity') as balance,
                accounts.budget_start_date::text, accounts.budget_opening_balance,
		  account_balance_at(accounts.budget_id,accounts.id,'infinity')
		    + (SELECT SUM(g.amount) FROM asset_revaluations g WHERE g.account_id = accounts.id)
		FROM accounts
		WHERE budget_id = $1 AND deleted = FALSE
		`, budgetId,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	accounts := make([]model.Account, 0)
	for rows.Next() {
		var a model.Account
		err := rows.Scan(
			&a.ID,
			&a.Name,
			&a.BudgetID,
			&a.TransferPayeeID,
			&a.Type,
			&a.Bank,
			&a.Suffix,
			&a.Closed,
			&a.CreatedAt,
			&a.UpdatedAt,
			&a.Balance, &a.BudgetStartDate, &a.BudgetOpeningBalance, &a.Value,
		)
		if err != nil {
			errorMsg := errors.New("Error while parsing account rows: ")
			return nil, errors.Join(errorMsg, err)
		}
		accounts = append(accounts, a)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return accounts, nil
}

func (r *accountRepo) GetById(ctx context.Context, budgetId uuid.UUID, accountId uuid.UUID) (*model.Account, error) {
	var a model.Account
	err := r.Executor(ctx).QueryRow(
		ctx, `
		  SELECT id, name, budget_id, transfer_payee_id, type, COALESCE(bank, ''), COALESCE(suffix, ''), closed, created_at, updated_at, budget_start_date::text,budget_opening_balance
		  FROM accounts 
		  WHERE id = $1 AND budget_id = $2 AND deleted = FALSE
		`,
		accountId, budgetId,
	).Scan(
		&a.ID,
		&a.Name,
		&a.BudgetID,
		&a.TransferPayeeID,
		&a.Type,
		&a.Bank,
		&a.Suffix,
		&a.Closed,
		&a.CreatedAt,
		&a.UpdatedAt, &a.BudgetStartDate, &a.BudgetOpeningBalance,
	)
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// GetBySuffix returns the one open account with this suffix. None, or more
// than one, is ErrNotFound: guessing between two cards would file a payment
// on the wrong one.
func (r *accountRepo) GetBySuffix(ctx context.Context, budgetId uuid.UUID, suffix string) (*model.Account, error) {
	rows, err := r.Executor(ctx).Query(
		ctx, `
		  SELECT id, name, budget_id, transfer_payee_id, type, COALESCE(bank, ''), COALESCE(suffix, ''), closed, created_at, updated_at, budget_start_date::text,budget_opening_balance
		  FROM accounts
		  WHERE budget_id = $1 AND deleted = FALSE AND closed = FALSE AND suffix = $2
		  LIMIT 2
		`,
		budgetId, suffix,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var found []model.Account
	for rows.Next() {
		var a model.Account
		if err := rows.Scan(
			&a.ID, &a.Name, &a.BudgetID, &a.TransferPayeeID, &a.Type, &a.Bank, &a.Suffix,
			&a.Closed, &a.CreatedAt, &a.UpdatedAt, &a.BudgetStartDate, &a.BudgetOpeningBalance,
		); err != nil {
			return nil, err
		}
		found = append(found, a)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(found) != 1 {
		if len(found) > 1 {
			logger.Logger(ctx).Warn("account suffix is ambiguous", "budgetId", budgetId, "suffix", suffix)
		}
		return nil, errNoRows
	}
	return &found[0], nil
}

func (r *accountRepo) Search(ctx context.Context, budgetId uuid.UUID, query string) ([]model.Account, error) {
	rows, err := r.Executor(ctx).Query(
		ctx, `
			SELECT 
				accounts.id,
				accounts.name,
				accounts.budget_id,
				accounts.transfer_payee_id,
				accounts.type,
				COALESCE(accounts.bank, ''),
				COALESCE(accounts.suffix, ''),
				accounts.closed,
				accounts.created_at,
				accounts.updated_at,
				account_balance_at(accounts.budget_id,accounts.id,'infinity') as balance,
                accounts.budget_start_date::text, accounts.budget_opening_balance
			FROM accounts
		  WHERE budget_id = $1 AND deleted = FALSE AND name LIKE $2
		`,
		budgetId, "%"+query+"%",
	)
	if err != nil {
		return nil, err
	}
	accounts := make([]model.Account, 0)
	defer rows.Close()
	for rows.Next() {
		var a model.Account
		err := rows.Scan(
			&a.ID,
			&a.Name,
			&a.BudgetID,
			&a.TransferPayeeID,
			&a.Type,
			&a.Bank,
			&a.Suffix,
			&a.Closed,
			&a.CreatedAt,
			&a.UpdatedAt,
			&a.Balance, &a.BudgetStartDate, &a.BudgetOpeningBalance,
		)
		if err != nil {
			return nil, err
		}
		accounts = append(accounts, a)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return accounts, nil
}

func (r *accountRepo) Create(ctx context.Context, account model.Account) (*model.Account, error) {
	if account.ID == uuid.Nil {
		account.ID = uuid.New()
	}
	var createdAcc model.Account
	err := r.Executor(ctx).QueryRow(
		ctx,
		`INSERT INTO accounts (
		  name, type, bank, suffix, budget_id, budget_start_date,budget_opening_balance, closed, deleted, created_at, updated_at, id
		 ) VALUES ($1, $2, NULLIF($3, ''), NULLIF($4, ''), $5, $6::text::date,$7, FALSE, FALSE, NOW(), NOW(), $8)
		 ON CONFLICT (id) DO NOTHING
		 RETURNING id, name, type, COALESCE(bank, ''), COALESCE(suffix, ''), budget_id`,
		account.Name, account.Type, account.Bank, account.Suffix, account.BudgetID, account.BudgetStartDate, account.BudgetOpeningBalance, account.ID,
	).Scan(&createdAcc.ID, &createdAcc.Name, &createdAcc.Type, &createdAcc.Bank, &createdAcc.Suffix, &createdAcc.BudgetID)
	if err != nil {
		return nil, err
	}
	createdAcc.BudgetStartDate, createdAcc.BudgetOpeningBalance = account.BudgetStartDate, account.BudgetOpeningBalance
	if account.BudgetOpeningBalance != nil {
		createdAcc.Balance = *account.BudgetOpeningBalance
	}
	return &createdAcc, nil
}

func (r *accountRepo) Update(ctx context.Context, budgetId uuid.UUID, id uuid.UUID, account model.Account) (*model.Account, error) {
	var a model.Account
	err := r.Executor(ctx).QueryRow(
		ctx,
		`UPDATE accounts a SET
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
		                       AND (r.account_id = a.id OR r.payee_id = a.transfer_payee_id))))
		 RETURNING id, name, budget_id, transfer_payee_id, type, COALESCE(bank, ''), COALESCE(suffix, ''), closed, created_at, updated_at, budget_start_date::text,budget_opening_balance`,
		account.Name, account.Bank, account.Suffix, account.Closed, id, budgetId,
	).Scan(&a.ID, &a.Name, &a.BudgetID, &a.TransferPayeeID, &a.Type, &a.Bank, &a.Suffix, &a.Closed, &a.CreatedAt, &a.UpdatedAt, &a.BudgetStartDate, &a.BudgetOpeningBalance)
	if errors.Is(err, repository.ErrNotFound) {
		var exists bool
		if qerr := r.Executor(ctx).QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM accounts WHERE id = $1 AND budget_id = $2 AND deleted = FALSE)`,
			id, budgetId,
		).Scan(&exists); qerr != nil {
			return nil, qerr
		}
		if exists {
			return nil, repository.ErrInUse
		}
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func (r *accountRepo) UpdateTransferPayee(ctx context.Context, accountId uuid.UUID, payeeId uuid.UUID) error {
	_, err := r.Executor(ctx).Exec(
		ctx,
		`UPDATE accounts SET transfer_payee_id = $1 WHERE id = $2`,
		payeeId, accountId,
	)
	return err
}
