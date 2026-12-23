package postgres

import (
	"context"
	"errors"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type loanMetadataRepo struct {
	BaseRepository
}

func NewLoanMetadataRepository(pool *pgxpool.Pool) repository.LoanMetadataRepository {
	return &loanMetadataRepo{BaseRepository: NewBaseRepository(pool)}
}

func (r *loanMetadataRepo) GetAllByBudgetId(ctx context.Context, budgetId uuid.UUID) ([]model.LoanMetadata, error) {
	rows, err := r.Executor(ctx).Query(ctx, `
		SELECT `+loanMetadataReturning+`
		FROM loan_metadata lm
		INNER JOIN accounts a ON a.id = lm.account_id
		WHERE a.budget_id = $1 AND a.deleted = FALSE`, budgetId)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var loans []model.LoanMetadata
	for rows.Next() {
		l, err := scanLoanMetadata(rows)
		if err != nil {
			errorMsg := errors.New("Error while parsing loan_metadata rows: ")
			return nil, errors.Join(errorMsg, err)
		}
		loans = append(loans, *l)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return loans, nil
}

// loanAccountTypes are the account types that can carry loan terms.
const loanAccountTypes = `('loan', 'mortgage', 'autoLoan', 'studentLoan', 'personalLoan', 'medicalDebt')`

const loanMetadataReturning = `lm.id, lm.account_id, lm.interest_rate, lm.original_balance, lm.monthly_payment,
	lm.loan_start_date, lm.first_payment_date, lm.payments_from, lm.interest_by_month,
	coalesce((SELECT n.number FROM loan_numbers n WHERE n.account_id = lm.account_id), ''),
	lm.category_id, lm.created_at, lm.updated_at`

func scanLoanMetadata(row interface{ Scan(...any) error }) (*model.LoanMetadata, error) {
	var l model.LoanMetadata
	if err := row.Scan(
		&l.ID, &l.AccountID, &l.InterestRate, &l.OriginalBalance, &l.MonthlyPayment,
		&l.LoanStartDate, &l.FirstPaymentDate, &l.PaymentsFrom, &l.InterestByMonth, &l.AccountNumber, &l.CategoryID, &l.CreatedAt, &l.UpdatedAt,
	); err != nil {
		return nil, err
	}
	return &l, nil
}

func (r *loanMetadataRepo) GetByAccountId(ctx context.Context, budgetId, accountId uuid.UUID) (*model.LoanMetadata, error) {
	return scanLoanMetadata(r.Executor(ctx).QueryRow(ctx, `
		SELECT `+loanMetadataReturning+`
		FROM loan_metadata lm
		JOIN accounts a ON a.id = lm.account_id AND a.budget_id = $1 AND a.deleted = FALSE
		WHERE lm.account_id = $2`,
		budgetId, accountId,
	))
}

// categoryInBudget is true for a NULL category or a live one of the budget
// ($1 budget, $2 category).
const categoryInBudget = `($2::uuid IS NULL OR EXISTS (
	SELECT 1 FROM categories c WHERE c.id = $2::uuid AND c.budget_id = $1 AND c.deleted = FALSE))`

func (r *loanMetadataRepo) Create(ctx context.Context, budgetId uuid.UUID, loan model.LoanMetadata) (*model.LoanMetadata, error) {
	return r.withNumber(ctx, loan.AccountNumber, func(ctx context.Context) (*model.LoanMetadata, error) {
		return scanLoanMetadata(r.Executor(ctx).QueryRow(ctx, `
		INSERT INTO loan_metadata AS lm (
			account_id, interest_rate, original_balance, monthly_payment,
			loan_start_date, first_payment_date, payments_from, interest_by_month, category_id, created_at, updated_at
		)
		SELECT a.id, $4, $5, $6, $7, $8, $9, $10, $2, NOW(), NOW()
		FROM accounts a
		WHERE a.id = $3 AND a.budget_id = $1 AND a.deleted = FALSE
		  AND a.type IN `+loanAccountTypes+` AND `+categoryInBudget+`
		RETURNING `+loanMetadataReturning,
			budgetId, loan.CategoryID, loan.AccountID,
			loan.InterestRate, loan.OriginalBalance, loan.MonthlyPayment, loan.LoanStartDate, loan.FirstPaymentDate, loan.PaymentsFrom, loan.InterestByMonth,
		))
	})
}

func (r *loanMetadataRepo) Update(
	ctx context.Context, budgetId, accountId uuid.UUID, loan model.LoanMetadata,
) (*model.LoanMetadata, error) {
	return r.withNumber(ctx, loan.AccountNumber, func(ctx context.Context) (*model.LoanMetadata, error) {
		return scanLoanMetadata(r.Executor(ctx).QueryRow(ctx, `
		UPDATE loan_metadata lm SET
			interest_rate = $4,
			original_balance = $5,
			monthly_payment = $6,
			loan_start_date = $7,
			first_payment_date = $8,
			payments_from = $9,
			interest_by_month = $10,
			category_id = $2,
			updated_at = NOW()
		FROM accounts a
		WHERE lm.account_id = $3 AND a.id = lm.account_id AND a.budget_id = $1 AND a.deleted = FALSE
		  AND `+categoryInBudget+`
		RETURNING `+loanMetadataReturning,
			budgetId, loan.CategoryID, accountId,
			loan.InterestRate, loan.OriginalBalance, loan.MonthlyPayment, loan.LoanStartDate, loan.FirstPaymentDate, loan.PaymentsFrom, loan.InterestByMonth,
		))
	})
}

// withNumber saves the loan, then its lender's number; an empty one removes it.
func (r *loanMetadataRepo) withNumber(
	ctx context.Context, number string, save func(context.Context) (*model.LoanMetadata, error),
) (*model.LoanMetadata, error) {
	var loan *model.LoanMetadata
	err := r.InTx(ctx, func(ctx context.Context) error {
		var err error
		if loan, err = save(ctx); err != nil {
			return err
		}
		loan.AccountNumber = number
		if number == "" {
			_, err = r.Executor(ctx).Exec(ctx, `DELETE FROM loan_numbers WHERE account_id = $1`, loan.AccountID)
			return err
		}
		_, err = r.Executor(ctx).Exec(ctx, `INSERT INTO loan_numbers(account_id, number) VALUES($1, $2)
			ON CONFLICT (account_id) DO UPDATE SET number = excluded.number`, loan.AccountID, number)
		return err
	})
	if err != nil {
		return nil, err
	}
	return loan, nil
}

func (r *loanMetadataRepo) Delete(ctx context.Context, budgetId, accountId uuid.UUID) error {
	tag, err := r.Executor(ctx).Exec(ctx, `
		DELETE FROM loan_metadata lm USING accounts a
		WHERE lm.account_id = $2 AND a.id = lm.account_id AND a.budget_id = $1`,
		budgetId, accountId,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return notFoundError("loan metadata")
	}
	return nil
}
