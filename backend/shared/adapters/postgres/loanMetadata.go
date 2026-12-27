package postgres

import (
	"context"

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
	return queryAll(ctx, r, byName[model.LoanMetadata], `
		SELECT `+loanMetadataReturning+`
		FROM loan_metadata lm
		INNER JOIN accounts a ON a.id = lm.account_id
		WHERE a.budget_id = $1 AND a.deleted = FALSE`, budgetId)
}

// loanAccountTypes are the account types that can carry loan terms.
const loanAccountTypes = `('loan', 'mortgage', 'autoLoan', 'studentLoan', 'personalLoan', 'medicalDebt')`

const loanMetadataReturning = `lm.id, lm.account_id, lm.interest_rate, lm.original_balance, lm.monthly_payment,
	lm.loan_start_date, lm.first_payment_date, lm.payments_from, lm.interest_by_month,
	coalesce((SELECT n.number FROM loan_numbers n WHERE n.account_id = lm.account_id), '') AS account_number,
	lm.category_id, lm.created_at, lm.updated_at`

func (r *loanMetadataRepo) GetByAccountId(ctx context.Context, budgetId, accountId uuid.UUID) (*model.LoanMetadata, error) {
	return queryOne(ctx, r, byName[model.LoanMetadata], `
		SELECT `+loanMetadataReturning+`
		FROM loan_metadata lm
		JOIN accounts a ON a.id = lm.account_id AND a.budget_id = $1 AND a.deleted = FALSE
		WHERE lm.account_id = $2`,
		budgetId, accountId)
}

// categoryInBudget is true for a NULL category or a live one of the budget
// ($1 budget, $2 category).
const categoryInBudget = `($2::uuid IS NULL OR EXISTS (
	SELECT 1 FROM categories c WHERE c.id = $2::uuid AND c.budget_id = $1 AND c.deleted = FALSE))`

func (r *loanMetadataRepo) Create(ctx context.Context, budgetId uuid.UUID, loan model.LoanMetadata) (*model.LoanMetadata, error) {
	return r.save(ctx, budgetId, loan.AccountID, loan, `
		INSERT INTO loan_metadata AS lm (
			account_id, interest_rate, original_balance, monthly_payment,
			loan_start_date, first_payment_date, payments_from, interest_by_month, category_id, created_at, updated_at
		)
		SELECT a.id, $4, $5, $6, $7, $8, $9, $10, $2, NOW(), NOW()
		FROM accounts a
		WHERE a.id = $3 AND a.budget_id = $1 AND a.deleted = FALSE
		  AND a.type IN `+loanAccountTypes+` AND `+categoryInBudget)
}

func (r *loanMetadataRepo) Update(
	ctx context.Context, budgetId, accountId uuid.UUID, loan model.LoanMetadata,
) (*model.LoanMetadata, error) {
	return r.save(ctx, budgetId, accountId, loan, `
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
		  AND `+categoryInBudget)
}

// save writes the loan, then its lender's number; an empty one removes it.
func (r *loanMetadataRepo) save(
	ctx context.Context, budgetId, accountId uuid.UUID, loan model.LoanMetadata, sql string,
) (*model.LoanMetadata, error) {
	var saved *model.LoanMetadata
	err := r.InTx(ctx, func(ctx context.Context) error {
		var err error
		saved, err = queryOne(ctx, r, byName[model.LoanMetadata], sql+` RETURNING `+loanMetadataReturning,
			budgetId, loan.CategoryID, accountId,
			loan.InterestRate, loan.OriginalBalance, loan.MonthlyPayment, loan.LoanStartDate,
			loan.FirstPaymentDate, loan.PaymentsFrom, loan.InterestByMonth)
		if err != nil {
			return err
		}
		saved.AccountNumber = loan.AccountNumber
		if loan.AccountNumber == "" {
			return r.exec(ctx, `DELETE FROM loan_numbers WHERE account_id = $1`, accountId)
		}
		return r.exec(ctx, `INSERT INTO loan_numbers(account_id, number) VALUES($1, $2)
			ON CONFLICT (account_id) DO UPDATE SET number = excluded.number`, accountId, loan.AccountNumber)
	})
	if err != nil {
		return nil, err
	}
	return saved, nil
}

func (r *loanMetadataRepo) Delete(ctx context.Context, budgetId, accountId uuid.UUID) error {
	return r.execOne(ctx, notFoundError("loan metadata"), `
		DELETE FROM loan_metadata lm USING accounts a
		WHERE lm.account_id = $2 AND a.id = lm.account_id AND a.budget_id = $1`, budgetId, accountId)
}
