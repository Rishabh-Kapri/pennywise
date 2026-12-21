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
type sourceKey struct{}

func WithAuditSource(ctx context.Context, source string) context.Context {
	return context.WithValue(ctx, sourceKey{}, source)
}

// write labels the existing unit of work without making services depend on a driver.
func write(ctx context.Context, db repository.DBTxn, kind string, fn func(context.Context) error) error {
	return db.Do(context.WithValue(ctx, actionKey{}, kind), fn)
}

func operation(ctx context.Context, kind string) model.AuditOperation {
	op := model.AuditOperation{ID: uuid.New(), BudgetID: utils.MustBudgetID(ctx), Kind: kind}
	if user, err := utils.UserIDFromContext(ctx); err == nil && user != uuid.Nil {
		op.UserID = &user
	}
	op.Source, _ = ctx.Value(sourceKey{}).(string)
	if utils.VerifiedInternalFromContext(ctx) {
		op.Source = "SERVICE/" + utils.CallerServiceFromContext(ctx)
	} else if utils.APIKeyFromContext(ctx) != nil {
		op.Source = "API_KEY"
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

var ErrInvalidPeriod = errors.New("invalid month")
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
		entries[i].CanUndo = utils.BudgetRoleFromContext(ctx).CanWrite() && undoable(ctx, e.Kind) && !e.Reversed
	}
	return entries, err
}

func undoable(ctx context.Context, kind string) bool {
	switch kind {
	case "CREATE_TRANSACTION":
		key := utils.APIKeyFromContext(ctx)
		return key == nil || key.HasScope(model.ScopeDelete)
	case "LINK_TRANSFER", "SET_ATTRIBUTION", "UPDATE_LOCATION", "BULK_APPROVE", "BULK_DELETE", "MOVE_MONEY", "UPDATE_TRANSACTION", "UPDATE_STATUS", "DELETE_TRANSACTION":
		return true
	}
	return false
}

func (s *AuditService) inverse(ctx context.Context, id uuid.UUID) ([]model.UndoStep, error) {
	budget := utils.MustBudgetID(ctx)
	kind, err := s.history.OriginalKind(ctx, budget, id)
	if err != nil {
		return nil, err
	}
	if !undoable(ctx, kind) {
		return nil, ErrUndoDenied
	}
	if kind != "MOVE_MONEY" {
		steps, err := s.history.TransactionInverse(ctx, budget, id)
		// Editing a payee can create a transfer counterpart. Reversing that
		// edit would delete a row even though the original kind was UPDATE.
		if key := utils.APIKeyFromContext(ctx); key != nil && !key.HasScope(model.ScopeDelete) {
			for _, step := range steps {
				if string(step.Patch["deleted"]) == "true" {
					return nil, ErrUndoDenied
				}
			}
		}
		return steps, err
	}
	legs, err := s.history.LockMove(ctx, budget, id)
	if err != nil {
		return nil, err
	}
	var steps []model.UndoStep
	for _, leg := range legs {
		leg.DeltaMinor = -leg.DeltaMinor
		steps = append(steps, model.UndoStep{AssignmentDelta: leg})
	}
	return steps, nil
}

func (s *AuditService) Preview(ctx context.Context, id uuid.UUID) (legs []model.UndoStep, err error) {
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
			if versions[leg.Key()] != leg.Version {
				return repository.ErrAuditConflict
			}
		}
		if len(legs) == 0 {
			return repository.ErrAuditConflict
		}
		op.Increment = legs[0].TransactionID == nil
		return s.writes.Do(ctx, op, func(ctx context.Context) error {
			if !op.Increment {
				return s.history.RestoreTransactions(ctx, op.BudgetID, legs)
			}
			deltas := make([]model.AssignmentDelta, len(legs))
			for i, l := range legs {
				deltas[i] = l.AssignmentDelta
			}
			return s.apply(ctx, op.BudgetID, deltas)
		})
	})
}

func (s *AuditService) Plan(ctx context.Context, month string, revision *int64) (model.MonthlyPlan, error) {
	var p model.MonthlyPlan
	if !monthPattern.MatchString(month) {
		return p, ErrInvalidPeriod
	}
	canWrite := utils.BudgetRoleFromContext(ctx).CanWrite()
	if revision != nil {
		if !canWrite {
			return p, ErrUndoDenied
		}
		op := operation(ctx, "SAVE_PLAN")
		if err := s.writes.Do(ctx, op, func(ctx context.Context) error { return s.history.SavePlan(ctx, op, month, *revision, true) }); err != nil {
			return p, err
		}
	}
	p, err := s.history.Plan(ctx, utils.MustBudgetID(ctx), month)
	p.CanWrite = canWrite
	return p, err
}

// Transfer reads both sides, optionally recording a person's confirmation of
// the requested entry. A checkpoint never writes to the transaction itself.
func (s *AuditService) Transfer(ctx context.Context, id uuid.UUID, version *int64) (model.TransferStatus, error) {
	canWrite := utils.BudgetRoleFromContext(ctx).CanWrite()
	if version != nil {
		if !canWrite {
			return model.TransferStatus{}, ErrUndoDenied
		}
		op := operation(ctx, "CONFIRM_TRANSFER")
		if err := s.writes.Do(ctx, op, func(ctx context.Context) error {
			return s.history.ConfirmTransfer(ctx, op, id, *version)
		}); err != nil {
			return model.TransferStatus{}, err
		}
	}
	status, err := s.history.Transfer(ctx, utils.MustBudgetID(ctx), id)
	status.CanConfirm = canWrite && status.Problem == ""
	return status, err
}

func (s *AuditService) TransferCandidates(ctx context.Context) ([]model.HistoricalTransfer, error) {
	return s.history.TransferCandidates(ctx, utils.MustBudgetID(ctx))
}

func (s *AuditService) ResolveTransfer(ctx context.Context, p model.HistoricalTransfer, separate bool) error {
	if !utils.BudgetRoleFromContext(ctx).CanWrite() {
		return ErrUndoDenied
	}
	apply := func(ctx context.Context) error {
		return s.history.ResolveTransfer(ctx, utils.MustBudgetID(ctx), p, separate)
	}
	if separate {
		return s.db.Do(ctx, apply)
	}
	return s.writes.Do(ctx, operation(ctx, "LINK_TRANSFER"), apply)
}
