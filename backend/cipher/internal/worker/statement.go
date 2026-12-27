package worker

import (
	"bytes"
	"context"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/factory"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/llmusage"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/progress"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/statementcheck"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/jobrunner"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/pipeline"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
)

// StatementDeps is what statement.extract runs with.
type StatementDeps struct {
	Broker    job.Broker
	Import    factory.StatementImportPipeline
	Passwords StatementPasswords
}

// statementExtract handles model.JobTypeStatementExtract: it reads an uploaded
// or emailed statement and queues saving its rows onto the import.
func statementExtract(deps StatementDeps) jobrunner.HandlerFunc {
	return jobrunner.ForBudget(func(
		ctx context.Context, j *job.Job, budgetID uuid.UUID, p model.StatementInput,
	) (any, error) {
		if p.ImportID == uuid.Nil {
			return nil, errs.New(errs.CodeJobInvalidPayload, "statement.extract has no importId")
		}
		jobrunner.ReportProgress(ctx, job.Progress{Message: "starting extraction"})

		// The typed password first, then each account's saved one, loaded
		// now so one saved after the upload counts when the job is retried.
		tries := deps.Passwords.saved(ctx, budgetID)
		if typed := deps.Passwords.typed(ctx, p); typed != "" {
			tries = append([]savedStatementPassword{{password: typed}}, tries...)
		}
		passwords := make([]string, len(tries))
		for i, t := range tries {
			passwords[i] = t.password
		}
		res, err := readStatement(ctx, deps.Import, budgetID, p.Data, passwords)
		if err != nil {
			if wait := waitForServer(ctx, j, err); wait != nil {
				return nil, wait
			}
			return nil, err
		}
		save := model.StatementSavePayload{ImportID: p.ImportID, Sections: res.Sections}
		if i := res.PasswordIndex; i >= 0 && i < len(tries) && tries[i].accountID != uuid.Nil {
			// A password two accounts share says nothing about which one this is.
			if onlyOwner(tries, i) {
				save.OpenedWith = &tries[i].accountID
			} else {
				logger.Logger(ctx).Info("statement opened with a password several accounts share; account left to the rows")
			}
		}

		// The API saves the rows onto the import; the key is the import, so a
		// retried extract gets back the save it already queued.
		saveID, err := jobrunner.EnqueueNext(ctx, deps.Broker, j,
			model.JobTypeStatementSave, model.QueuePennywise,
			"statement:"+p.ImportID.String(), save,
		)
		rows := 0
		for _, s := range res.Sections {
			rows += len(s.Rows)
		}
		return map[string]any{"rows": rows, "nextJobId": saveID}, err
	})
}

// readStatement reads the PDF with the budget's extract step and checks the
// rows against the balances the statement printed. When they don't check out,
// or it printed nothing to check against, the fallback step reads it again and
// the better of the two reads is kept. A fallback that can't run or fails
// leaves the first read. A file that isn't a PDF (a bank's CSV export) gets
// no fallback.
func readStatement(
	ctx context.Context,
	steps factory.StatementImportPipeline,
	budgetID uuid.UUID,
	pdf []byte,
	passwords []string,
) (res model.StatementExtractResponse, err error) {
	log := logger.Logger(ctx).With("budgetId", budgetID)
	read := func(reader ports.StatementImport, purpose model.LLMUsagePurpose) (model.StatementExtractResponse, error) {
		return reader.ExtractStatement(llmusage.WithPurpose(withJobProgress(ctx), purpose), pdf, passwords)
	}
	// Counts and reasons only: the rows are the user's statement.
	logRead := func(step string, check statementcheck.Result, more ...any) {
		log.Info("statement read", append([]any{"step", step, "ok", check.OK(), "rows", check.Rows,
			"verified", check.Verified, "sections", check.Sections, "reasons", check.Reasons}, more...)...)
	}

	extractor, err := steps.Extract(ctx, budgetID)
	if err != nil {
		return res, err
	}
	if res, err = read(extractor, model.LLMPurposeStatementExtract); err != nil {
		return res, err
	}
	check := statementcheck.Check(res)
	logRead("extract", check)
	// The fallback readers read PDFs; a bank's CSV export is read exactly once.
	if check.OK() || !bytes.HasPrefix(bytes.TrimLeft(pdf, "\x00\t\r\n "), []byte("%PDF-")) {
		return res, nil
	}
	if on, err := steps.Enabled(ctx, budgetID, pipeline.StepStatementFallback); err != nil {
		return res, err
	} else if !on {
		log.Info("statement fallback is turned off, keeping the first read")
		return res, nil
	}

	jobrunner.ReportProgress(ctx, job.Progress{Message: "rows don't check out, reading again"})
	fallback, err := steps.Fallback(ctx, budgetID)
	if err != nil {
		log.Warn("statement fallback can't run, keeping the first read", "status", errs.StatusOf(err))
		return res, nil
	}
	again, err := read(fallback, model.LLMPurposeStatementFallback)
	if err != nil {
		if ctx.Err() == nil {
			log.Warn("statement fallback failed, keeping the first read", "status", errs.StatusOf(err))
		}
		return res, ctx.Err()
	}
	againCheck, kept := statementcheck.Check(again), "extract"
	if statementcheck.Better(againCheck, check) {
		res, kept = again, "fallback"
	}
	logRead("fallback", againCheck, "kept", kept)
	return res, nil
}

// withJobProgress forwards progress reports from services and adapters to the
// running job's progress, so they don't need to know they run in a job.
func withJobProgress(ctx context.Context) context.Context {
	return progress.With(ctx, func(s progress.Step) {
		jobrunner.ReportProgress(ctx, job.Progress{Message: s.Name, Current: s.Current, Total: s.Total})
	})
}
