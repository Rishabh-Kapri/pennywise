package postgres

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type payeeRepo struct {
	BaseRepository
}

func NewPayeesRepository(pool *pgxpool.Pool) repository.PayeesRepository {
	return &payeeRepo{BaseRepository: NewBaseRepository(pool)}
}

func (r *payeeRepo) GetAll(ctx context.Context, budgetId uuid.UUID) ([]model.Payee, error) {
	return queryAll(ctx, r, byName[model.Payee], `
		SELECT id, name, budget_id, transfer_account_id, created_at, updated_at
		FROM payees WHERE budget_id = $1 AND deleted = FALSE`, budgetId)
}

func (r *payeeRepo) Search(ctx context.Context, budgetId uuid.UUID, query string) ([]model.Payee, error) {
	return queryAll(ctx, r, byName[model.Payee], `SELECT id, name, budget_id, transfer_account_id, created_at, updated_at FROM payees
		   WHERE budget_id = $1 AND deleted = FALSE AND name = $2`, budgetId, query)
}

func (r *payeeRepo) GetById(ctx context.Context, budgetId, id uuid.UUID) (*model.Payee, error) {
	return queryOne(ctx, r, byName[model.Payee], `
		  SELECT id, name, budget_id, transfer_account_id
		  FROM payees
		  WHERE id = $1 AND budget_id = $2 AND deleted = FALSE
		`, id, budgetId)
}

func (r *payeeRepo) Create(ctx context.Context, payee model.Payee) (*model.Payee, error) {
	return queryOne(ctx, r, byName[model.Payee], `
				INSERT INTO payees (
				name, budget_id, transfer_account_id
				) VALUES ($1, $2, $3)
				RETURNING id, name, transfer_account_id
			`, payee.Name, payee.BudgetID, payee.TransferAccountID)
}

func (r *payeeRepo) DeleteById(ctx context.Context, budgetId uuid.UUID, id uuid.UUID) error {
	// Retire the payee's rules with it: cipher resolves a matched rule's payee
	// with deleted = FALSE, so a surviving rule would fail the email pipeline.
	deleted, err := r.execChanged(ctx, `
		 WITH target AS (
		   SELECT id FROM payees p
		   WHERE p.id = $1 AND p.budget_id = $2 AND p.deleted = FALSE
		     AND NOT EXISTS (SELECT 1 FROM transactions t WHERE t.payee_id = p.id AND t.deleted = FALSE)
		     AND NOT EXISTS (SELECT 1 FROM recurring_transactions r WHERE r.payee_id = p.id AND r.deleted = FALSE)
		 ), retired_rules AS (
		   UPDATE payee_rules SET deleted = TRUE, updated_at = NOW()
		   WHERE payee_id IN (SELECT id FROM target) AND budget_id = $2 AND deleted = FALSE
		 ), retired_embeddings AS (
		   DELETE FROM entity_embeddings
		   WHERE entity_type = 'payee' AND entity_id IN (SELECT id FROM target) AND budget_id = $2
		 )
		 UPDATE payees SET
		   deleted = TRUE,
		   updated_at = NOW()
		WHERE id IN (SELECT id FROM target)`,
		id, budgetId)
	if err != nil || deleted {
		return err
	}
	// Still used: deleting it would leave transactions and recurring
	// rules pointing at a payee that can't be saved again. Merge instead.
	exists, err := queryValue[bool](ctx, r,
		`SELECT EXISTS (SELECT 1 FROM payees WHERE id = $1 AND budget_id = $2 AND deleted = FALSE)`,
		id, budgetId)
	if err != nil {
		return err
	}
	if exists {
		return repository.ErrInUse
	}
	return notFoundError("Payee")
}

func (r *payeeRepo) Update(ctx context.Context, budgetId uuid.UUID, id uuid.UUID, payee model.Payee) error {
	changed, err := r.execChanged(ctx, `
		UPDATE payees SET name = $1, updated_at = NOW()
		WHERE id = $2 AND budget_id = $3 AND deleted = FALSE`,
		payee.Name, id, budgetId)
	if !changed {
		return notFoundError("Payee")
	}
	return err
}

func (r *payeeRepo) GetStats(ctx context.Context, budgetId uuid.UUID) ([]model.PayeeStats, error) {
	return queryList(ctx, r, byName[model.PayeeStats], `
		SELECT p.id AS payee_id,
		       COALESCE(t.txn_count, 0) AS transaction_count,
		       COALESCE(t.inflow, 0)::float8 AS total_inflow,
		       COALESCE(t.outflow, 0)::float8 AS total_outflow,
		       t.last_used,
		       t.top_category_id,
		       COALESCE(r.rule_count, 0) AS rule_count
		FROM payees p
		LEFT JOIN (
		  SELECT payee_id,
		         COUNT(*) AS txn_count,
		         SUM(amount) FILTER (WHERE amount > 0) AS inflow,
		         -SUM(amount) FILTER (WHERE amount < 0) AS outflow,
		         MAX(date) AS last_used,
		         mode() WITHIN GROUP (ORDER BY category_id) FILTER (WHERE category_parts IS NULL) AS top_category_id
		  FROM transactions
		  WHERE budget_id = $1 AND deleted = FALSE AND status <> 'REJECTED' AND payee_id IS NOT NULL
		  GROUP BY payee_id
		) t ON t.payee_id = p.id
		LEFT JOIN (
		  SELECT payee_id, COUNT(*) AS rule_count
		  FROM payee_rules
		  WHERE budget_id = $1 AND deleted = FALSE
		  GROUP BY payee_id
		) r ON r.payee_id = p.id
		WHERE p.budget_id = $1 AND p.deleted = FALSE`, budgetId)
}

// Merge moves everything that references the source payees onto the target,
// then soft-deletes the sources, all in one transaction (the caller's, when
// ctx carries one). The caller validates the ids.
func (r *payeeRepo) Merge(
	ctx context.Context,
	budgetId, targetId uuid.UUID,
	sourceIds []uuid.UUID,
) (*model.PayeeMergeResult, error) {
	result := &model.PayeeMergeResult{TargetID: targetId, MergedPayees: len(sourceIds)}
	var ignored int64
	repoints := []struct {
		moved *int64
		sql   string
	}{
		{&result.Transactions, `
			UPDATE transactions SET payee_id = $1, updated_at = NOW(), version = version + 1
			WHERE payee_id = ANY($2) AND budget_id = $3`},
		{&result.Rules, `
			UPDATE payee_rules SET payee_id = $1, updated_at = NOW()
			WHERE payee_id = ANY($2) AND budget_id = $3 AND deleted = FALSE`},
		{&result.Recurring, `
			UPDATE recurring_transactions SET payee_id = $1, updated_at = NOW()
			WHERE payee_id = ANY($2) AND budget_id = $3`},
		{&ignored, `
			UPDATE bills SET payee_id = $1, updated_at = NOW()
			WHERE payee_id = ANY($2) AND budget_id = $3`},
		{&result.Embeddings, `
			UPDATE transaction_embeddings SET payee_id = $1, updated_at = NOW()
			WHERE payee_id = ANY($2) AND budget_id = $3`},
		{&ignored, `
			UPDATE cipher_predictions SET
			  predicted_payee_id = CASE WHEN predicted_payee_id = ANY($2) THEN $1 ELSE predicted_payee_id END,
			  actual_payee_id = CASE WHEN actual_payee_id = ANY($2) THEN $1 ELSE actual_payee_id END,
			  updated_at = NOW()
			WHERE (predicted_payee_id = ANY($2) OR actual_payee_id = ANY($2)) AND budget_id = $3`},
		{&ignored, `
			UPDATE counterparty_aliases SET payee_id = $1, updated_at = NOW()
			WHERE payee_id = ANY($2) AND budget_id = $3`},
		{&ignored, `UPDATE memory_feedback SET payee_id = $1 WHERE payee_id = ANY($2) AND budget_id = $3`},
		{&ignored, `UPDATE memory_feedback SET suggested_payee_id = $1 WHERE suggested_payee_id = ANY($2) AND budget_id = $3`},
		{&ignored, `UPDATE memory_notes SET payee_id = $1 WHERE payee_id = ANY($2) AND budget_id = $3`},
	}
	err := r.InTx(ctx, func(ctx context.Context) error {
		for _, repoint := range repoints {
			tag, err := r.Executor(ctx).Exec(ctx, repoint.sql, targetId, sourceIds, budgetId)
			if err != nil {
				return err
			}
			*repoint.moved = tag.RowsAffected()
		}

		// the sources' name embeddings would keep resolving queries to dead ids
		if err := r.exec(ctx, `
			DELETE FROM entity_embeddings
			WHERE entity_type = 'payee' AND entity_id = ANY($1) AND budget_id = $2`, sourceIds, budgetId); err != nil {
			return err
		}
		return r.exec(ctx, `
			UPDATE payees SET deleted = TRUE, updated_at = NOW()
			WHERE id = ANY($1) AND budget_id = $2`, sourceIds, budgetId)
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
