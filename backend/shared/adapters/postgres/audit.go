package postgres

import (
	"context"
	"errors"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type auditRepo struct{ BaseRepository }

func NewAudit(pool *pgxpool.Pool) *auditRepo { return &auditRepo{NewBaseRepository(pool)} }

type operationKey struct{}

func (r *auditRepo) Do(ctx context.Context, op model.AuditOperation, fn func(context.Context) error) error {
	if outer, ok := ctx.Value(operationKey{}).(model.AuditOperation); ok && txFromContext(ctx) != nil {
		if outer.BudgetID != op.BudgetID || op.Reverses != nil {
			return repository.ErrAuditConflict
		}
		return fn(ctx)
	}
	return r.InTx(ctx, func(ctx context.Context) error {
		db := r.Executor(ctx)
		funding := op.Kind == "SET_ASSIGNMENT" || op.Kind == "MOVE_MONEY" || op.Increment
		if funding {
			if err := r.lockPlan(ctx, op.BudgetID); err != nil {
				return err
			}
		}
		actor, mode := "SYSTEM", "set"
		if op.UserID != nil {
			actor = "USER"
		}
		if op.Increment {
			mode = "increment"
		}
		_, err := db.Exec(ctx, `INSERT INTO audit_operations(id,budget_id,actor_type,actor_user_id,operation_type,source,reverses_operation_id)
   VALUES($1,$2,$3,$4,$5,coalesce(nullif($7,''),'API'),$6)`, op.ID, op.BudgetID, actor, op.UserID, op.Kind, op.Reverses, op.Source)
		var pg *pgconn.PgError
		if errors.As(err, &pg) && pg.Code == "23505" {
			return repository.ErrAuditConflict
		}
		if err != nil {
			return err
		}
		bind := func(id, mode string) error {
			_, err := db.Exec(ctx, `SELECT set_config('pennywise.operation_id',$1,true),set_config('pennywise.assignment_mode',$2,true)`, id, mode)
			return err
		}
		if err := bind(op.ID.String(), mode); err != nil {
			return err
		}
		if err := fn(context.WithValue(ctx, operationKey{}, op)); err != nil {
			return err
		}
		if funding {
			if err := r.captureFunded(ctx, op); err != nil {
				return err
			}
		}
		// A caller may own a longer transaction, e.g. a statement import.
		return bind("", "")
	})
}

func (r *auditRepo) History(ctx context.Context, budget uuid.UUID, before *uuid.UUID) ([]model.AuditEntry, error) {
	rows, err := r.Executor(ctx).Query(ctx, `
 WITH page AS (
  SELECT * FROM audit_operations o WHERE budget_id=$1
   AND ($2::uuid IS NULL OR (created_at,id)<(SELECT created_at,id FROM audit_operations WHERE budget_id=$1 AND id=$2))
   AND EXISTS (SELECT FROM audit_history h WHERE h.budget_id=$1 AND h.operation_id=o.id)
  ORDER BY created_at DESC,id DESC LIMIT 30
 )
 SELECT o.id,o.operation_type,o.source,o.created_at,o.actor_user_id,coalesce(nullif(g.name,''),o.actor_type),
  o.reverses_operation_id, EXISTS(SELECT FROM audit_operations u WHERE u.budget_id=$1 AND u.reverses_operation_id=o.id),
  (SELECT jsonb_agg(jsonb_build_object('entity',h.entity_type,'id',h.entity_id,'version',h.entity_version,
     'action',h.action,'label',CASE WHEN h.entity_type IN ('accounts','loan_split','loan_balance_check','loan_prepayment','loan_settlement','asset_valuation','card_due','emi_plan') THEN (SELECT name FROM accounts WHERE budget_id=$1 AND id=h.entity_id) WHEN h.entity_type='bill' THEN coalesce((SELECT party FROM bills WHERE budget_id=$1 AND id=h.entity_id),'Bill') WHEN h.entity_type='plan_goal' THEN coalesce(h.changes->'name'->>'to',h.changes->'name'->>'from','Goal') WHEN h.entity_type='expected_payment' THEN
      coalesce((SELECT party FROM expected_payments WHERE budget_id=$1 AND id=h.entity_id),h.changes->'party'->>'to') WHEN h.entity_type='document_sharing' THEN 'Document sharing' WHEN h.entity_type='account_owners' THEN
      coalesce((SELECT name FROM accounts WHERE budget_id=$1 AND id=h.entity_id),'Account') WHEN h.entity_type='budget_people' THEN
      coalesce((SELECT name FROM budget_people WHERE budget_id=$1 AND id=h.entity_id),h.changes->'name'->>'from','Household member') WHEN h.entity_type='transfer_confirmations' THEN 'Transfer confirmation' WHEN h.entity_type='balance_checkpoints' THEN 'Statement closing balance' WHEN h.entity_type='monthly_plans' THEN 'Original plan · '||h.month WHEN h.month IS NOT NULL THEN coalesce(c.name,'Removed category')||' · '||h.month
      ELSE coalesce(p.name||' · '||t.date,'Transaction '||left(h.entity_id::text,8)) END,
     'fields',CASE WHEN h.entity_type='budget_people' AND h.changes ? 'user_id' THEN
       (h.changes - 'user_id') || jsonb_build_object('login',jsonb_build_object('type','set',
         'from',CASE WHEN h.changes->'user_id'->>'from' IS NOT NULL THEN 'Linked' END,
         'to',CASE WHEN h.changes->'user_id'->>'to' IS NOT NULL THEN 'Linked' END))
       ELSE h.changes END) ORDER BY h.id)
   FROM audit_history h LEFT JOIN categories c ON c.budget_id=$1 AND c.id=h.category_id
   LEFT JOIN transactions t ON h.entity_type='transactions' AND t.budget_id=$1 AND t.id=h.entity_id
   LEFT JOIN payees p ON p.budget_id=$1 AND p.id=t.payee_id
   WHERE h.budget_id=$1 AND h.operation_id=o.id
   AND (o.operation_type<>'SET_ACCOUNT_OWNERS' OR h.entity_type<>'transactions'))
 FROM page o LEFT JOIN budget_members m ON m.budget_id=$1 AND m.user_id=o.actor_user_id `+googleIdentity+`
 ORDER BY o.created_at DESC,o.id DESC`, budget, before)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []model.AuditEntry{}
	for rows.Next() {
		var a model.AuditEntry
		if err := rows.Scan(&a.ID, &a.Kind, &a.Source, &a.CreatedAt, &a.UserID, &a.Actor, &a.Reverses, &a.Reversed, &a.Changes); err != nil {
			return nil, err
		}
		result = append(result, a)
	}
	return result, rows.Err()
}

func (r *auditRepo) LockMove(ctx context.Context, budget, id uuid.UUID) ([]model.AssignmentDelta, error) {
	if err := r.lockPlan(ctx, budget); err != nil {
		return nil, err
	}
	// Keep every original leg, even when a category was deleted. An inner join
	// that lost a leg would turn a transfer into a Ready to Assign adjustment.
	rows, err := r.Executor(ctx).Query(ctx, `
 SELECT h.category_id,h.month,h.entity_id,h.entity_version,
  ((h.changes->'budgeted'->>'delta')::numeric*100)::bigint
 FROM audit_operations o JOIN audit_history h ON h.budget_id=o.budget_id AND h.operation_id=o.id
 WHERE o.budget_id=$1 AND o.id=$2 AND o.operation_type='MOVE_MONEY' AND h.entity_type='monthly_budgets'
 AND NOT EXISTS (SELECT FROM audit_operations u WHERE u.budget_id=$1 AND u.reverses_operation_id=o.id)
 ORDER BY h.category_id`, budget, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type leg struct {
		model.AssignmentDelta
		row      uuid.UUID
		original int64
	}
	var legs []leg
	for rows.Next() {
		var l leg
		if err := rows.Scan(&l.CategoryID, &l.Month, &l.row, &l.original, &l.DeltaMinor); err != nil {
			return nil, err
		}
		legs = append(legs, l)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(legs) == 0 {
		return nil, repository.ErrAuditConflict
	}
	var result []model.AssignmentDelta
	for _, l := range legs {
		err := r.Executor(ctx).QueryRow(ctx, `
 SELECT c.name,b.version,(b.budgeted*100)::bigint
 FROM monthly_budgets b JOIN categories c ON c.budget_id=b.budget_id AND c.id=b.category_id
 WHERE b.budget_id=$1 AND b.id=$2 AND b.category_id=$3 AND b.month=$4 AND NOT c.deleted AND NOT c.is_system
 FOR UPDATE OF c,b`, budget, l.row, l.CategoryID, l.Month).Scan(&l.Category, &l.Version, &l.CurrentMinor)
		if errors.Is(err, repository.ErrNotFound) {
			return nil, repository.ErrAuditConflict
		}
		if err != nil {
			return nil, err
		}
		// An absolute edit or a gap in history makes applying a delta unsafe.
		var increments int64
		err = r.Executor(ctx).QueryRow(ctx, `SELECT count(*) FROM audit_history WHERE budget_id=$1 AND entity_type='monthly_budgets'
 AND entity_id=$2 AND entity_version>$3 AND changes->'budgeted'->>'type'='increment'`, budget, l.row, l.original).Scan(&increments)
		if err != nil {
			return nil, err
		}
		if increments != l.Version-l.original {
			return nil, repository.ErrAuditConflict
		}
		result = append(result, l.AssignmentDelta)
	}
	return result, nil
}
