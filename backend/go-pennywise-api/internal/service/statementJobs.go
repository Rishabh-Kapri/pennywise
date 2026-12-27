package service

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// StatementJobs follows the jobs that read an import, and queues them again.
type StatementJobs struct {
	imports statementStore
	// store reads the import's jobs; nil on the memory job driver, where an
	// import's progress and failure aren't visible.
	store job.JobStore
	tx    repository.DBTxn
}

// apply fills a processing import's progress from its jobs, and marks
// it failed when one of them has stopped for good. Clients learn about live
// changes from the job updates on the websocket; this is what a page sees
// when it loads.
func (s *StatementJobs) apply(ctx context.Context, imp *model.StatementImport) {
	if imp.Status != model.StatementImportProcessing || imp.JobID == nil || s.store == nil {
		return
	}
	jobs, err := s.list(ctx, *imp.JobID)
	if err != nil {
		logger.Logger(ctx).Warn("could not read statement jobs", "statementId", imp.ID, "error", err)
		return
	}
	for _, j := range jobs {
		switch j.Status {
		case job.DeadJobStatus, job.CancelledJobStatus:
			message := j.LastError
			if message == "" {
				message = "reading the statement was stopped"
			}
			if err := s.imports.Fail(ctx, imp.ID, message); err != nil {
				logger.Logger(ctx).Warn("could not mark statement failed", "statementId", imp.ID, "error", err)
				return
			}
			imp.Status = model.StatementImportFailed
			imp.Error = &message
			return
		case job.QueuedJobStatus, job.RunningJobStatus:
			imp.Stage = "waiting"
			if j.Type == model.JobTypeStatementSave {
				imp.Stage = "saving rows"
			}
			var p job.Progress
			if len(j.Progress) > 0 && json.Unmarshal(j.Progress, &p) == nil && p.Message != "" {
				imp.Stage = p.Message
				imp.PagesProcessed, imp.PageCount = p.Current, p.Total
			}
		}
	}
}

// list returns the import's statement.extract job and the jobs it
// queued, extract first.
func (s *StatementJobs) list(ctx context.Context, jobID uuid.UUID) ([]job.Job, error) {
	extract, err := s.store.GetJobByID(ctx, jobID)
	if err != nil {
		return nil, err
	}
	rest, err := s.store.ListByRoot(ctx, jobID)
	if err != nil {
		return nil, err
	}
	out := []job.Job{*extract}
	for _, j := range rest {
		if j.ID != extract.ID {
			out = append(out, j)
		}
	}
	return out, nil
}

// Retry queues a failed import's dead jobs again.
func (s *StatementJobs) Retry(ctx context.Context, id uuid.UUID) (*model.StatementImport, error) {
	budgetID := utils.MustBudgetID(ctx)
	imp, err := s.imports.loadOwn(ctx, budgetID, id)
	if err != nil {
		return nil, err
	}
	if imp.Status != model.StatementImportFailed {
		return nil, errs.New(errs.CodeInvalidArgument, "only a failed statement can be retried")
	}
	if imp.JobID == nil {
		return nil, errs.New(errs.CodeInvalidArgument, "this statement was read before jobs; upload it again")
	}
	if s.store == nil {
		return nil, errs.New(
			errs.CodeInvalidArgument,
			"statements can't be retried without a job store; upload it again",
		)
	}

	jobs, err := s.list(ctx, *imp.JobID)
	if err != nil {
		return nil, err
	}
	// The import goes back to processing before any job is re-queued: a job
	// that finished first would find it failed and drop its result. One
	// transaction, so a job that can't be re-queued leaves it failed.
	err = s.tx.Do(ctx, func(ctx context.Context) error {
		if err := s.imports.Restart(ctx, budgetID, id); err != nil {
			if errors.Is(err, repository.ErrNotFound) {
				return errs.New(errs.CodeInvalidArgument, "only a failed statement can be retried")
			}
			return err
		}
		retried := 0
		for _, j := range jobs {
			if j.Status != job.DeadJobStatus {
				continue
			}
			if _, err := s.store.RetryDead(ctx, j.ID, jobActor(ctx)); err != nil {
				return err
			}
			retried++
		}
		if retried == 0 {
			return errs.New(errs.CodeInvalidArgument, "nothing to retry; upload the statement again")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.imports.load(ctx, budgetID, id)
}

// FailInterrupted is called once at startup; see the repository method.
func (s *StatementJobs) FailInterrupted(ctx context.Context) {
	n, err := s.imports.FailInterrupted(ctx, "extraction was interrupted by a server restart; upload it again")
	if err != nil {
		logger.Logger(ctx).Warn("could not mark interrupted statement imports", "error", err)
		return
	}
	if n > 0 {
		logger.Logger(ctx).Info("marked interrupted statement imports failed", "count", n)
	}
}
