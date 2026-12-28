package postgres

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
)

// statementImportProgress moves an import through its job.
type statementImportProgress struct {
	BaseRepository
}

func (r *statementImportProgress) UpdateProgress(ctx context.Context, id uuid.UUID, pagesProcessed int) error {
	return r.exec(ctx, `
		UPDATE statement_imports SET pages_processed = $2, updated_at = NOW()
		WHERE id = $1`, id, pagesProcessed)
}

func (r *statementImportProgress) Complete(
	ctx context.Context,
	id uuid.UUID,
	sections []model.StatementSection,
	droppedRows int,
) error {
	return r.exec(ctx, `
		UPDATE statement_imports
		SET status = 'ready', error = NULL, sections = $2, dropped_rows = $3,
			pages_processed = page_count, updated_at = NOW(), version = version + 1
		WHERE id = $1 AND status = 'processing' AND deleted = FALSE`, id, nonNilSections(sections), droppedRows)
}

func (r *statementImportProgress) Fail(ctx context.Context, id uuid.UUID, message string) error {
	return r.exec(ctx, `
		UPDATE statement_imports SET status = 'failed', error = $2, updated_at = NOW()
		WHERE id = $1 AND status = 'processing'`, id, message)
}

// SetJobID names the statement.extract job that reads the import.
func (r *statementImportProgress) SetJobID(ctx context.Context, id uuid.UUID, jobID uuid.UUID) error {
	return r.execOne(ctx, errNoRows,
		`UPDATE statement_imports SET job_id = $2, updated_at = NOW() WHERE id = $1`, id, jobID,
	)
}

func (r *statementImportProgress) Restart(ctx context.Context, budgetId uuid.UUID, id uuid.UUID) error {
	return r.execOne(ctx, errNoRows, `
		UPDATE statement_imports
		SET status = 'processing', error = NULL, pages_processed = 0, updated_at = NOW()
		WHERE budget_id = $1 AND id = $2 AND deleted = FALSE AND status = 'failed'`, budgetId, id)
}

func (r *statementImportProgress) FailInterrupted(ctx context.Context, message string) (int64, error) {
	tag, err := r.Executor(ctx).Exec(ctx, `
		UPDATE statement_imports SET status = 'failed', error = $1, updated_at = NOW()
		WHERE status = 'processing' AND deleted = FALSE AND job_id IS NULL`,
		message,
	)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
