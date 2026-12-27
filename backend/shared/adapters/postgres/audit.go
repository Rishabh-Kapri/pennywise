package postgres

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// auditRepo is what the audit trail makes possible, one repository each.
type auditRepo struct {
	BaseRepository
	auditedTxn
	auditHistoryRepo
	checkpointRepo
	planRepo
	transferRepo
	undoRepo
}

func NewAudit(pool *pgxpool.Pool) *auditRepo {
	base := NewBaseRepository(pool)
	plans := planRepo{base}
	return &auditRepo{
		base,
		auditedTxn{base, plans},
		auditHistoryRepo{base, plans},
		checkpointRepo{base},
		plans,
		transferRepo{base},
		undoRepo{base},
	}
}

// auditedTxn records who did what, and captures a month's plan once funded.
type auditedTxn struct {
	BaseRepository
	plans planRepo
}

type operationKey struct{}

func (r *auditedTxn) Do(ctx context.Context, op model.AuditOperation, fn func(context.Context) error) error {
	if outer, ok := ctx.Value(operationKey{}).(model.AuditOperation); ok && txFromContext(ctx) != nil {
		if outer.BudgetID != op.BudgetID || op.Reverses != nil {
			return repository.ErrAuditConflict
		}
		return fn(ctx)
	}
	return r.InTx(ctx, func(ctx context.Context) error {
		funding := op.Kind == "SET_ASSIGNMENT" || op.Kind == "MOVE_MONEY" || op.Increment
		if funding {
			if err := r.plans.lockPlan(ctx, op.BudgetID); err != nil {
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
		err := r.exec(ctx, `INSERT INTO audit_operations(id,budget_id,actor_type,actor_user_id,operation_type,source,reverses_operation_id)
   VALUES($1,$2,$3,$4,$5,coalesce(nullif($7,''),'API'),$6)`, op.ID, op.BudgetID, actor, op.UserID, op.Kind, op.Reverses, op.Source)
		if isUniqueViolation(err) {
			return repository.ErrAuditConflict
		}
		if err != nil {
			return err
		}
		bind := func(id, mode string) error {
			return r.exec(ctx, `SELECT set_config('pennywise.operation_id',$1,true),set_config('pennywise.assignment_mode',$2,true)`, id, mode)
		}
		if err := bind(op.ID.String(), mode); err != nil {
			return err
		}
		if err := fn(context.WithValue(ctx, operationKey{}, op)); err != nil {
			return err
		}
		if funding {
			if err := r.plans.captureFunded(ctx, op); err != nil {
				return err
			}
		}
		// A caller may own a longer transaction, e.g. a statement import.
		return bind("", "")
	})
}

// recordChange adds one change to the operation's history.
func (r *BaseRepository) recordChange(
	ctx context.Context,
	op model.AuditOperation,
	entity string,
	id uuid.UUID,
	version int64,
	action string,
	changes map[string]any,
) error {
	return r.exec(ctx, `INSERT INTO audit_history(budget_id,operation_id,entity_type,entity_id,entity_version,action,changes)
 VALUES($1,$2,$3,$4,$5,$6,$7)`, op.BudgetID, op.ID, entity, id, version, action, changes)
}

// setTo is a change that leaves a field at value.
func setTo(value any) map[string]any {
	return map[string]any{"type": "set", "to": value}
}
