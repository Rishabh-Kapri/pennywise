package service

import (
	"bytes"
	"context"
	"errors"
	"slices"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/google/uuid"
)

type AuditService struct {
	db          repository.DBTxn
	writes      repository.AuditedTxn
	history     repository.AuditRepository
	assignments repository.AssignmentWriter
}

func NewAuditService(db repository.DBTxn, w repository.AuditedTxn, h repository.AuditRepository, a repository.AssignmentWriter) *AuditService {
	return &AuditService{db, w, h, a}
}

type actionKey struct{}

// write labels the existing unit of work without making services depend on a driver.
func write(ctx context.Context, db repository.DBTxn, kind string, fn func(context.Context) error) error {
	return db.Do(context.WithValue(ctx, actionKey{}, kind), fn)
}

func operation(ctx context.Context, kind string) model.AuditOperation {
	op := model.AuditOperation{ID: uuid.New(), BudgetID: utils.MustBudgetID(ctx), Kind: kind}
	if user, err := utils.UserIDFromContext(ctx); err == nil && user != uuid.Nil {
		op.UserID = &user
	}
	return op
}

// Do decorates DBTxn for existing services. Unlabelled work (e.g. learning)
// still uses the same transaction manager.
func (s *AuditService) Do(ctx context.Context, fn func(context.Context) error) error {
	kind, ok := ctx.Value(actionKey{}).(string)
	if !ok {
		return s.db.Do(ctx, fn)
	}
	return s.writes.Do(ctx, operation(ctx, kind), fn)
}

var ErrInvalidMove = errors.New("invalid money move")
var ErrUndoDenied = errors.New("write access required")

// A nil endpoint means Ready to Assign, which is computed from assignments.
type MoneyMove struct {
	From        *uuid.UUID `json:"from"`
	To          *uuid.UUID `json:"to"`
	Month       string     `json:"month"`
	AmountMinor int64      `json:"amountMinor"`
}

func (s *AuditService) Move(ctx context.Context, m MoneyMove) (uuid.UUID, error) {
	if !utils.BudgetRoleFromContext(ctx).CanWrite() {
		return uuid.Nil, ErrUndoDenied
	}
	if !monthPattern.MatchString(m.Month) || m.AmountMinor <= 0 || m.AmountMinor > 999999999999 ||
		(m.From == nil && m.To == nil) || (m.From != nil && m.To != nil && *m.From == *m.To) {
		return uuid.Nil, ErrInvalidMove
	}
	op := operation(ctx, "MOVE_MONEY")
	op.Increment = true
	var legs []model.AssignmentDelta
	for id, delta := range map[*uuid.UUID]int64{m.From: -m.AmountMinor, m.To: m.AmountMinor} {
		if id != nil {
			legs = append(legs, model.AssignmentDelta{CategoryID: *id, Month: m.Month, DeltaMinor: delta})
		}
	}
	slices.SortFunc(legs, func(a, b model.AssignmentDelta) int { return bytes.Compare(a.CategoryID[:], b.CategoryID[:]) })
	err := s.writes.Do(ctx, op, func(ctx context.Context) error {
		return s.apply(ctx, op.BudgetID, legs)
	})
	return op.ID, err
}

func (s *AuditService) apply(ctx context.Context, budget uuid.UUID, legs []model.AssignmentDelta) error {
	for _, leg := range legs {
		if err := s.assignments.Adjust(ctx, budget, leg.CategoryID, leg.Month, leg.DeltaMinor); err != nil {
			return err
		}
	}
	return nil
}

func (s *AuditService) History(ctx context.Context, before *uuid.UUID) ([]model.AuditEntry, error) {
	entries, err := s.history.History(ctx, utils.MustBudgetID(ctx), before)
	for i, e := range entries {
		entries[i].CanUndo = utils.BudgetRoleFromContext(ctx).CanWrite() && e.Kind == "MOVE_MONEY" && !e.Reversed
	}
	return entries, err
}

func (s *AuditService) inverse(ctx context.Context, id uuid.UUID) ([]model.AssignmentDelta, error) {
	legs, err := s.history.LockMove(ctx, utils.MustBudgetID(ctx), id)
	if err != nil {
		return nil, err
	}
	for i := range legs {
		legs[i].DeltaMinor = -legs[i].DeltaMinor
	}
	return legs, nil
}

func (s *AuditService) Preview(ctx context.Context, id uuid.UUID) (legs []model.AssignmentDelta, err error) {
	if !utils.BudgetRoleFromContext(ctx).CanWrite() {
		return nil, ErrUndoDenied
	}
	err = s.db.Do(ctx, func(ctx context.Context) error {
		var e error
		legs, e = s.inverse(ctx, id)
		return e
	})
	return
}

func (s *AuditService) Undo(ctx context.Context, id uuid.UUID, versions map[uuid.UUID]int64) error {
	if !utils.BudgetRoleFromContext(ctx).CanWrite() {
		return ErrUndoDenied
	}
	op := operation(ctx, "UNDO")
	op.Increment = true
	op.Reverses = &id
	// Lock and validate before inserting the reversal so the original still
	// qualifies as unreversed. A unique constraint settles concurrent requests.
	return s.db.Do(ctx, func(ctx context.Context) error {
		legs, err := s.inverse(ctx, id)
		if err != nil {
			return err
		}
		if len(versions) != len(legs) {
			return repository.ErrAuditConflict
		}
		for _, leg := range legs {
			if versions[leg.CategoryID] != leg.Version {
				return repository.ErrAuditConflict
			}
		}
		return s.writes.Do(ctx, op, func(ctx context.Context) error { return s.apply(ctx, op.BudgetID, legs) })
	})
}
