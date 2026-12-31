package postgres

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type payeeRuleRepo struct {
	BaseRepository
}

func NewPayeeRuleRepository(pool *pgxpool.Pool) repository.PayeeRuleRepository {
	return &payeeRuleRepo{BaseRepository: NewBaseRepository(pool)}
}

func (r *payeeRuleRepo) CreatePayeeRule(ctx context.Context, payeeMatch model.PayeeRule) error {
	return r.exec(ctx, `
		INSERT INTO payee_rules (budget_id, payee_id, category_id, match_string, match_type, deleted) 
		VALUES ($1, $2, $3, $4, COALESCE(NULLIF($5, ''), 'EXACT')::payee_match_type, FALSE)
		ON CONFLICT (budget_id, match_string)
		DO UPDATE SET
		  payee_id = EXCLUDED.payee_id,
		  category_id = EXCLUDED.category_id,
		  match_type = EXCLUDED.match_type,
		  deleted = FALSE,
		  updated_at = NOW()
		`,
		payeeMatch.BudgetID,
		payeeMatch.PayeeID,
		payeeMatch.CategoryID,
		payeeMatch.MatchString,
		payeeMatch.MatchType,
	)
}

func (r *payeeRuleRepo) FindByMatchString(ctx context.Context, budgetId uuid.UUID, matchString string) (*model.PayeeRule, error) {
	rule, err := queryOne(ctx, r, byName[model.PayeeRule], `
		  SELECT id, budget_id, payee_id, category_id, match_string, match_type, created_at, updated_at
		  FROM payee_rules
		  WHERE budget_id = $1
		    AND deleted = FALSE
		    AND (
		      (match_type = 'EXACT' AND match_string = $2)
		      OR
		      (match_type = 'PATTERN' AND $2 ILIKE match_string)
		    )
		  ORDER BY match_type ASC
		  LIMIT 1`, budgetId, matchString)
	return rule, orNotFound(err, nil)
}

func (r *payeeRuleRepo) FindByPayeeID(ctx context.Context, budgetId uuid.UUID, payeeId uuid.UUID) ([]model.PayeeRuleDetails, error) {
	return queryAll(ctx, r, byName[model.PayeeRuleDetails], `
		  SELECT pr.id, pr.budget_id, pr.payee_id, pr.category_id, c.name AS category_name, pr.match_string, pr.match_type, pr.created_at, pr.updated_at
		  FROM payee_rules pr
		  LEFT JOIN categories c ON c.id = pr.category_id AND c.budget_id = pr.budget_id AND c.deleted = FALSE
		  WHERE pr.budget_id = $1
		    AND pr.payee_id = $2
		    AND pr.deleted = FALSE
		  ORDER BY pr.match_string ASC`, budgetId, payeeId)
}

// GetAll lists every live rule in the budget with its payee and category names,
// for searching rules across payees.
func (r *payeeRuleRepo) GetAll(ctx context.Context, budgetId uuid.UUID) ([]model.PayeeRuleDetails, error) {
	return queryList(ctx, r, byName[model.PayeeRuleDetails], `
		  SELECT pr.id, pr.budget_id, pr.payee_id, pr.category_id, c.name AS category_name, p.name AS payee_name, pr.match_string, pr.match_type, pr.created_at, pr.updated_at
		  FROM payee_rules pr
		  JOIN payees p ON p.id = pr.payee_id AND p.budget_id = pr.budget_id AND p.deleted = FALSE
		  LEFT JOIN categories c ON c.id = pr.category_id AND c.budget_id = pr.budget_id AND c.deleted = FALSE
		  WHERE pr.budget_id = $1
		    AND pr.deleted = FALSE
		  ORDER BY pr.match_string ASC`, budgetId)
}

// Update edits a live rule. A deleted rule keeps its match string, which is
// unique per budget, so one holding the new string is removed first. It is
// ErrDuplicate when a live rule holds it.
func (r *payeeRuleRepo) Update(ctx context.Context, budgetId uuid.UUID, id uuid.UUID, payeeRule model.PayeeRule) error {
	err := r.InTx(ctx, func(ctx context.Context) error {
		if err := r.exec(ctx, `
		  DELETE FROM payee_rules
		  WHERE budget_id = $1
		    AND match_string = $2
		    AND id <> $3
		    AND deleted = TRUE`, budgetId, payeeRule.MatchString, id); err != nil {
			return err
		}
		return r.execOne(ctx, notFoundError("Payee rule"), `
		  UPDATE payee_rules
		  SET category_id = $1,
		      match_string = $2,
		      match_type = COALESCE(NULLIF($3, ''), 'EXACT')::payee_match_type,
		      updated_at = NOW()
		  WHERE id = $4
		    AND budget_id = $5
		    AND payee_id = $6
		    AND deleted = FALSE`,
			payeeRule.CategoryID,
			payeeRule.MatchString,
			payeeRule.MatchType,
			id,
			budgetId,
			payeeRule.PayeeID,
		)
	})
	if isUniqueViolation(err) {
		return repository.ErrDuplicate
	}
	return err
}

func (r *payeeRuleRepo) DeleteByID(ctx context.Context, budgetId uuid.UUID, id uuid.UUID) error {
	return r.exec(ctx, `
		  UPDATE payee_rules
		  SET deleted = TRUE,
		      updated_at = NOW()
		  WHERE id = $1
		    AND budget_id = $2
		    AND deleted = FALSE`, id, budgetId)
}
