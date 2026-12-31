package postgres

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// budgetAccountTypes are the on-budget account types; everything else
// (asset, liability and the loan types) is tracked off-budget.
const budgetAccountTypes = `('checking', 'savings', 'creditCard')`

type reportRepo struct{ BaseRepository }

func NewReportRepository(pool *pgxpool.Pool) repository.ReportRepository {
	return &reportRepo{NewBaseRepository(pool)}
}

// reportRows runs a report's query; its SQL names what it uses of q.
func reportRows[T any](ctx context.Context, r *reportRepo, q model.ReportParams, sql string) ([]T, error) {
	return queryAll(ctx, r, byName[T], sql, pgx.NamedArgs{
		"budget": q.BudgetID, "start": q.Start, "end": q.End, "person": q.Person,
		"accounts": q.AccountIDs, "categories": q.CategoryIDs, "tags": q.TagIDs,
	})
}

const reportMonth = `TO_CHAR(date_trunc('month', t.date::date), 'YYYY-MM') AS month`

// What the budget screen counts as activity (category_flows, migration 00040):
// live, non-rejected transactions on budget accounts, categorized transfers
// included. Dates are TEXT 'YYYY-MM-DD'; zero-padded ISO strings compare
// correctly lexicographically so the (budget_id, date) index stays usable.
const (
	onBudgetAccounts = `
		JOIN budgets b ON b.id = t.budget_id
		JOIN accounts a ON a.id = t.account_id AND a.budget_id = t.budget_id AND NOT a.deleted AND a.type IN ` + budgetAccountTypes
	inReport = inPeriod + inAccounts
	inPeriod = `
		WHERE t.budget_id = @budget AND t.deleted = FALSE AND t.status <> 'REJECTED' AND t.date >= @start AND t.date < @end
			AND (COALESCE(cardinality(@tags::uuid[]), 0) = 0 OR t.tag_ids && @tags)`
	inAccounts = `
			AND (COALESCE(cardinality(@accounts::uuid[]), 0) = 0 OR t.account_id = ANY(@accounts))`
	inCategories = `
			AND (COALESCE(cardinality(@categories::uuid[]), 0) = 0 OR t.category_id = ANY(@categories))`
	// Income and spending keep the attribution saved at posting time, even on
	// joint accounts. Holdings use current ownership for the entire chart.
	byPerson = `
			AND CASE @person::text WHEN '' THEN TRUE WHEN 'joint' THEN t.attribution_type = 'JOINT'
				WHEN 'unknown' THEN t.attribution_type = 'UNKNOWN' ELSE t.person_id::text = @person END`
	// The inflow category and the credit-card payments group aren't spending.
	isSpending = `
			c.is_system = FALSE AND c.id IS DISTINCT FROM (b.metadata ->> 'inflowCategoryId')::uuid
			AND ((b.metadata ->> 'ccGroupId') IS NULL OR c.category_group_id IS DISTINCT FROM (b.metadata ->> 'ccGroupId')::uuid)`
	isInflow = `t.category_id = (b.metadata ->> 'inflowCategoryId')::uuid`
)

// ownedBy filters by account ID before aggregation. Joining each owner to
// ledger rows would multiply the balances of jointly held accounts.
func ownedBy(account string) string {
	return `
			AND CASE @person::text WHEN '' THEN TRUE
				WHEN 'unknown' THEN ` + account + ` NOT IN (SELECT account_id FROM account_owners WHERE budget_id = @budget)
				ELSE ` + account + ` IN (SELECT account_id FROM account_owners WHERE budget_id = @budget GROUP BY account_id
					HAVING CASE @person WHEN 'joint' THEN count(*) > 1 ELSE count(*) = 1 AND bool_or(person_id::text = @person) END) END`
}

// GetIncomeRows returns Ready to Assign inflows on on-budget accounts.
// Transfers (a fund sale is not earned income) and opening balances are flagged
// rather than dropped, so each report can leave them out or show them apart.
func (r *reportRepo) GetIncomeRows(ctx context.Context, q model.ReportParams) ([]model.IncomeRow, error) {
	return reportRows[model.IncomeRow](ctx, r, q, `
		SELECT `+reportMonth+`,
			COALESCE(t.payee_id, '00000000-0000-0000-0000-000000000000'::uuid) AS payee_id,
			COALESCE(p.name, '') AS payee_name,
			COALESCE(t.payee_id = (b.metadata ->> 'startingBalPayeeId')::uuid, FALSE) AS opening,
			t.transfer_account_id IS NOT NULL AS transfer,
			SUM(t.amount) AS amount
		FROM transaction_lines t`+onBudgetAccounts+`
		LEFT JOIN payees p ON p.id = t.payee_id AND p.budget_id = t.budget_id`+inReport+byPerson+`
			AND `+isInflow+`
		GROUP BY month, t.payee_id, p.name, opening, transfer
		ORDER BY month`)
}

// GetExpenseRows returns net activity per category and month. It excludes
// system/hidden categories, matching GetAllSimplified and the legacy reports
// behavior.
func (r *reportRepo) GetExpenseRows(ctx context.Context, q model.ReportParams) ([]model.ExpenseRow, error) {
	return reportRows[model.ExpenseRow](ctx, r, q, `
		SELECT `+reportMonth+`, c.category_group_id AS group_id, cg.name AS group_name,
			c.id AS category_id, c.name AS category_name, SUM(t.amount) AS net
		FROM transaction_lines t`+onBudgetAccounts+`
		JOIN categories c ON c.id = t.category_id AND c.budget_id = t.budget_id AND c.deleted = FALSE
		JOIN category_groups cg ON cg.id = c.category_group_id AND cg.budget_id = t.budget_id AND cg.deleted = FALSE
		`+inReport+byPerson+inCategories+`
			AND c.hidden = FALSE AND `+isSpending+`
		GROUP BY month, c.category_group_id, cg.name, c.id, c.name
		ORDER BY month`)
}

// GetCashFlowSpendingRows returns net activity per category and month on
// on-budget accounts, excluding transfers (money moved to an investment is
// not spent). Hidden categories stay in: their history is real spending.
// Uncategorized activity comes back under the nil group/category id.
func (r *reportRepo) GetCashFlowSpendingRows(ctx context.Context, q model.ReportParams) ([]model.ExpenseRow, error) {
	return reportRows[model.ExpenseRow](ctx, r, q, `
		SELECT `+reportMonth+`,
			COALESCE(c.category_group_id, '00000000-0000-0000-0000-000000000000'::uuid) AS group_id,
			COALESCE(cg.name, 'Uncategorized') AS group_name,
			COALESCE(c.id, '00000000-0000-0000-0000-000000000000'::uuid) AS category_id,
			COALESCE(c.name, 'Uncategorized') AS category_name,
			SUM(t.amount) AS net
		FROM transaction_lines t`+onBudgetAccounts+`
		LEFT JOIN categories c ON c.id = t.category_id AND c.budget_id = t.budget_id
		LEFT JOIN category_groups cg ON cg.id = c.category_group_id AND cg.budget_id = t.budget_id
		`+inReport+byPerson+inCategories+`
			AND t.transfer_account_id IS NULL AND (c.id IS NULL OR (`+isSpending+`))
		GROUP BY 1, 2, 3, 4, 5
		ORDER BY month`)
}

// GetNetWorthByMonth returns one point per month in the range (gap months
// included via generate_series) with cumulative asset/liability balances.
// Everything before the range counts in its first month, so a range starting
// mid-history is still correct. Closed accounts are included (their history is
// real); deleted accounts/transactions are excluded. Loan accounts are left out:
// their principal lives in loan_metadata and payments include interest, so the
// report amortizes them separately (GetLoanBalanceInputs).
func (r *reportRepo) GetNetWorthByMonth(ctx context.Context, q model.ReportParams) ([]model.NetWorthPoint, error) {
	return reportRows[model.NetWorthPoint](ctx, r, q, `
		WITH worth AS (
			-- money moved, plus what valuations say assets gained or lost
			SELECT budget_id, account_id, date, amount FROM account_ledger
			UNION ALL SELECT budget_id, account_id, date, amount FROM asset_revaluations
		),
		monthly AS (
			SELECT GREATEST(date_trunc('month', t.date::date)::date, @start::text::date) AS month,
				SUM(t.amount) FILTER (WHERE a.type IN ('checking', 'savings', 'asset')) AS assets,
				SUM(t.amount) FILTER (WHERE a.type = 'asset') AS investments,
				SUM(t.amount) FILTER (WHERE a.type IN ('creditCard', 'liability')) AS liabilities
			FROM worth t
			JOIN accounts a ON a.id = t.account_id AND a.budget_id = t.budget_id AND a.deleted = FALSE
			WHERE t.budget_id = @budget AND t.date < @end::text`+inAccounts+ownedBy("t.account_id")+`
			GROUP BY 1
		)
		SELECT
			TO_CHAR(m, 'YYYY-MM') AS month,
			COALESCE(SUM(mo.assets) OVER (ORDER BY m), 0) AS assets,
			COALESCE(SUM(mo.investments) OVER (ORDER BY m), 0) AS investments,
			COALESCE(SUM(mo.liabilities) OVER (ORDER BY m), 0) AS liabilities
		FROM generate_series(@start::text::date, @end::text::date - interval '1 month', interval '1 month') m
		LEFT JOIN monthly mo ON mo.month = m::date
		ORDER BY m`)
}

// GetTransferFlowRows returns, per month and off-budget account, the money
// moved between it and on-budget accounts, read from the on-budget leg. The
// leg's category is ignored for In/Out; inflows that carry a regular
// category (not Ready to Assign) are counted separately so the report can
// say how many were filed that way. The account filter matches either side, so
// an off-budget account shows its own flows; each leg is still read once.
func (r *reportRepo) GetTransferFlowRows(ctx context.Context, q model.ReportParams) ([]model.TransferFlowRow, error) {
	const recategorized = `FILTER (WHERE t.amount > 0 AND t.category_id IS NOT NULL AND (` + isInflow + `) IS NOT TRUE)`
	return reportRows[model.TransferFlowRow](ctx, r, q, `
		SELECT `+reportMonth+`,
			ta.id AS account_id, ta.name AS account_name, ta.type AS account_type, ta.closed,
			COALESCE(SUM(t.amount) FILTER (WHERE t.amount > 0), 0) AS "in",
			COALESCE(-SUM(COALESCE(-lp.amount,t.amount)) FILTER (WHERE t.amount < 0), 0) AS "out",
			COUNT(*) `+recategorized+` AS recategorized_count,
			COALESCE(SUM(t.amount) `+recategorized+`, 0) AS recategorized_amount
		FROM transactions t`+onBudgetAccounts+`
		LEFT JOIN linked_loan_payments lp ON lp.budget_id=t.budget_id AND lp.id=t.transfer_transaction_id
			AND t.amount<0 AND NOT lp.needs_review
		JOIN accounts ta ON ta.id = coalesce(lp.account_id,t.transfer_account_id) AND ta.budget_id = t.budget_id AND ta.deleted = FALSE
		`+inPeriod+ownedBy("ta.id")+`
			AND (COALESCE(cardinality(@accounts::uuid[]), 0) = 0 OR t.account_id = ANY(@accounts) OR ta.id = ANY(@accounts))
			AND ta.type NOT IN `+budgetAccountTypes+`
		GROUP BY 1, ta.id, ta.name, ta.type, ta.closed
		ORDER BY month`)
}

// GetLoanBalanceInputs returns every loan account that has loan metadata,
// with the net amount booked to it per month before q.End. Accounts are
// filtered by q.AccountIDs when given, like the rest of net worth.
func (r *reportRepo) GetLoanBalanceInputs(ctx context.Context, q model.ReportParams) ([]model.LoanBalanceInput, error) {
	return reportRows[model.LoanBalanceInput](ctx, r, q, `
		SELECT
			t.account_id, t.loan_start_date AS start_date, t.original_balance::float8 AS original_balance, t.interest_rate::float8 AS interest_rate,
			t.monthly_payment::float8 AS monthly_payment, t.first_payment_date AS first_payment, t.payments_from, t.interest_by_month,
			(SELECT settled_on::text FROM loan_settlements WHERE account_id = a.id AND settled_on < @end::text::date) AS settled_on,
			(SELECT COALESCE(jsonb_object_agg(month, amount), '{}') FROM (
				SELECT TO_CHAR(date_trunc('month', p.date::date), 'YYYY-MM') AS month, SUM(p.amount - COALESCE(x.amount, 0))::float8 AS amount
				FROM loan_postings p LEFT JOIN loan_prepaid x ON x.id = p.id AND x.account_id = p.account_id
				WHERE p.account_id = a.id AND p.budget_id = a.budget_id AND p.date < @end
					-- a payment that was only a prepayment isn't a recorded EMI for any linked loan
					AND (p.amount <> COALESCE(x.amount, 0) OR NOT EXISTS (SELECT FROM loan_prepayments m WHERE m.payment_id = p.id))
				GROUP BY 1) monthly) AS payments,
			(SELECT jsonb_agg(jsonb_build_object('EffectiveOn',effective_on,'Amount',amount,'Rate',rate) ORDER BY effective_on)
			 FROM loan_terms WHERE account_id=a.id AND budget_id=a.budget_id AND effective_on<@end::text::date) AS terms,
			(SELECT jsonb_agg(jsonb_build_object('Date',date,'Amount',amount) ORDER BY date,id)
			 FROM loan_prepaid WHERE account_id=a.id AND budget_id=a.budget_id AND date<@end) AS prepayments
		FROM accounts a
		JOIN loan_metadata t ON t.account_id = a.id AND t.deleted = FALSE
		WHERE a.budget_id = @budget AND a.deleted = FALSE`+inAccounts+ownedBy("a.id")+`
		ORDER BY a.id`)
}
