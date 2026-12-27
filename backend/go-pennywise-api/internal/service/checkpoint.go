package service

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

type CheckpointService struct {
	statements repository.StatementImportRepository
	audit      *AuditService
}

func NewCheckpointService(s repository.StatementImportRepository, a *AuditService) *CheckpointService {
	return &CheckpointService{s, a}
}

// The client supplies only the statement identity and the revision it saw.
// Never substitute the last transaction date for a missing closing date.
func (s *CheckpointService) Check(ctx context.Context, id uuid.UUID, index int, confirm *int64) (*model.Checkpoint, error) {
	budget := utils.MustBudgetID(ctx)
	writeAllowed := utils.BudgetRoleFromContext(ctx).CanWrite()
	if confirm != nil && !writeAllowed {
		return nil, ErrUndoDenied
	}
	imp, err := s.statements.GetByID(ctx, budget, id)
	if err != nil {
		return nil, err
	}
	if imp.Status != model.StatementImportReady || index < 0 || index >= len(imp.Sections) {
		return nil, repository.ErrNotFound
	}
	sec := imp.Sections[index]
	cutoff := sec.PeriodEnd
	if cutoff == nil {
		cutoff = sec.StatementDate
	}
	if sec.AccountID == nil || sec.ClosingBalance == nil || cutoff == nil || (sec.Currency != "" && !strings.EqualFold(sec.Currency, "INR")) {
		return nil, nil
	}
	if _, err := time.Parse(time.DateOnly, *cutoff); err != nil {
		return nil, nil
	}
	c := &model.Checkpoint{StatementID: id, AccountID: *sec.AccountID, Section: index, Version: imp.Version, Cutoff: *cutoff, Expected: roundCents(*sec.ClosingBalance)}
	// A card prints debt as positive and an overpayment as negative. The ledger reverses both.
	if sec.Kind == model.StatementKindCard && c.Expected != 0 {
		c.Expected = -c.Expected
	}
	if confirm != nil {
		if *confirm != imp.Version {
			return nil, repository.ErrAuditConflict
		}
		op := operation(ctx, "VERIFY_BALANCE")
		if err := s.audit.writes.Do(ctx, op, func(ctx context.Context) error { return s.audit.history.Verify(ctx, op, *c) }); err != nil {
			return nil, err
		}
	}
	if err := s.audit.history.Checkpoint(ctx, budget, c); err != nil {
		return nil, err
	}
	c.CanVerify = writeAllowed && !c.Verified && c.Expected == c.Actual
	return c, nil
}
