package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type statementImportRepo struct {
	BaseRepository
}

func NewStatementImportRepository(pool *pgxpool.Pool) repository.StatementImportRepository {
	return &statementImportRepo{BaseRepository: NewBaseRepository(pool)}
}

const statementImportColumns = `
	id, budget_id, file_name, file_hash, status, error, job_id, page_count, pages_processed,
	default_account_id, sections, dropped_rows, source_text, file_path, created_at, updated_at, version, imported_by`

func scanStatementImport(row pgx.Row) (*model.StatementImport, error) {
	var imp model.StatementImport
	var sections []byte
	err := row.Scan(
		&imp.ID,
		&imp.BudgetID,
		&imp.FileName,
		&imp.FileHash,
		&imp.Status,
		&imp.Error,
		&imp.JobID,
		&imp.PageCount,
		&imp.PagesProcessed,
		&imp.DefaultAccountID,
		&sections,
		&imp.DroppedRows,
		&imp.SourceText,
		&imp.FilePath,
		&imp.CreatedAt,
		&imp.UpdatedAt,
		&imp.Version, &imp.ImportedBy,
	)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(sections, &imp.Sections); err != nil {
		return nil, err
	}
	if imp.Sections == nil {
		imp.Sections = []model.StatementSection{}
	}
	for _, s := range imp.Sections {
		imp.RowCount += len(s.Rows)
	}
	imp.HasFile = imp.FilePath != ""
	return &imp, nil
}

func (r *statementImportRepo) Create(ctx context.Context, imp model.StatementImport) (*model.StatementImport, error) {
	sections, err := json.Marshal(nonNilSections(imp.Sections))
	if err != nil {
		return nil, err
	}
	// The caller may pick the ID, so a job queued first can already name it.
	if imp.ID == uuid.Nil {
		imp.ID = uuid.New()
	}
	return scanStatementImport(r.Executor(ctx).QueryRow(ctx, `
		INSERT INTO statement_imports (
			id, budget_id, file_name, file_hash, status, page_count, default_account_id, sections, source_text,
			job_id, file_path, imported_by
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, COALESCE($12,(SELECT user_id FROM budgets WHERE id=$2)))
		RETURNING `+statementImportColumns,
		imp.ID,
		imp.BudgetID,
		imp.FileName,
		imp.FileHash,
		imp.Status,
		imp.PageCount,
		imp.DefaultAccountID,
		sections,
		imp.SourceText,
		imp.JobID,
		imp.FilePath, imp.ImportedBy,
	))
}

func (r *statementImportRepo) GetByID(ctx context.Context, budgetId uuid.UUID, id uuid.UUID) (*model.StatementImport, error) {
	return scanStatementImport(r.Executor(ctx).QueryRow(ctx, `
		SELECT `+statementImportColumns+`
		FROM statement_imports
		WHERE budget_id = $1 AND id = $2 AND deleted = FALSE AND ($3::uuid[] IS NULL OR imported_by=ANY($3))`,
		budgetId, id, utils.OriginalReaders(ctx),
	))
}

func (r *statementImportRepo) FindByHash(ctx context.Context, budgetId uuid.UUID, hash string) (*model.StatementImport, error) {
	imp, err := scanStatementImport(r.Executor(ctx).QueryRow(ctx, `
		SELECT `+statementImportColumns+`
		FROM statement_imports
		WHERE budget_id = $1 AND file_hash = $2 AND deleted = FALSE AND status <> 'failed'
		ORDER BY created_at DESC
		LIMIT 1`,
		budgetId, hash,
	))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return imp, err
}

func (r *statementImportRepo) ClaimOriginal(ctx context.Context, b, id uuid.UUID, hash string, u uuid.UUID) error {
	tag, err := r.Executor(ctx).Exec(ctx, `UPDATE statement_imports SET imported_by=$4
 WHERE budget_id=$1 AND id=$2 AND file_hash=$3 AND imported_by IS NULL AND NOT deleted`, b, id, hash, u)
	if err == nil && tag.RowsAffected() != 1 {
		return repository.ErrNotFound
	}
	return err
}

// LockFileHash implements [repository.StatementImportRepository].
func (r *statementImportRepo) LockFileHash(ctx context.Context, budgetId uuid.UUID, hash string) error {
	_, err := r.Executor(ctx).Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`,
		"statement|"+budgetId.String()+"|"+hash)
	return err
}

func (r *statementImportRepo) List(ctx context.Context, budgetId uuid.UUID, limit int) ([]model.StatementImport, error) {
	rows, err := r.Executor(ctx).Query(ctx, `
		SELECT
			id, budget_id, file_name, status, error, job_id, page_count, pages_processed,
			default_account_id, dropped_rows, file_path, created_at, updated_at, imported_by,
			COALESCE((
				SELECT SUM(jsonb_array_length(COALESCE(s->'rows', '[]'::jsonb)))
				FROM jsonb_array_elements(sections) s
			), 0)::int AS row_count,
			ARRAY(
				SELECT DISTINCT (s->>'accountId')::uuid
				FROM jsonb_array_elements(sections) s
				WHERE COALESCE(s->>'accountId', '') <> ''
			) AS account_ids,
			COALESCE((
				SELECT jsonb_agg(s - 'rows' - 'emiPlans' - 'rewards')
				FROM jsonb_array_elements(sections) s
			), '[]'::jsonb) AS summary
		FROM statement_imports
		WHERE budget_id = $1 AND deleted = FALSE AND ($3::uuid[] IS NULL OR imported_by=ANY($3))
		ORDER BY created_at DESC
		LIMIT $2`,
		budgetId, limit, utils.OriginalReaders(ctx),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	imports := make([]model.StatementImport, 0)
	for rows.Next() {
		var imp model.StatementImport
		var summary []byte
		if err := rows.Scan(
			&imp.ID,
			&imp.BudgetID,
			&imp.FileName,
			&imp.Status,
			&imp.Error,
			&imp.JobID,
			&imp.PageCount,
			&imp.PagesProcessed,
			&imp.DefaultAccountID,
			&imp.DroppedRows,
			&imp.FilePath,
			&imp.CreatedAt,
			&imp.UpdatedAt, &imp.ImportedBy,
			&imp.RowCount,
			&imp.AccountIDs,
			&summary,
		); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(summary, &imp.Summary); err != nil {
			return nil, err
		}
		imp.HasFile = imp.FilePath != ""
		imp.Sections = []model.StatementSection{}
		imports = append(imports, imp)
	}
	return imports, rows.Err()
}

func (r *statementImportRepo) UpdateProgress(ctx context.Context, id uuid.UUID, pagesProcessed int) error {
	_, err := r.Executor(ctx).Exec(ctx, `
		UPDATE statement_imports SET pages_processed = $2, updated_at = NOW()
		WHERE id = $1`,
		id, pagesProcessed,
	)
	return err
}

func (r *statementImportRepo) Complete(
	ctx context.Context,
	id uuid.UUID,
	sections []model.StatementSection,
	droppedRows int,
) error {
	body, err := json.Marshal(nonNilSections(sections))
	if err != nil {
		return err
	}
	_, err = r.Executor(ctx).Exec(ctx, `
		UPDATE statement_imports
		SET status = 'ready', error = NULL, sections = $2, dropped_rows = $3,
			pages_processed = page_count, updated_at = NOW(), version = version + 1
		WHERE id = $1 AND status = 'processing' AND deleted = FALSE`,
		id, body, droppedRows,
	)
	return err
}

func (r *statementImportRepo) Fail(ctx context.Context, id uuid.UUID, message string) error {
	_, err := r.Executor(ctx).Exec(ctx, `
		UPDATE statement_imports SET status = 'failed', error = $2, updated_at = NOW()
		WHERE id = $1 AND status = 'processing'`,
		id, message,
	)
	return err
}

// SetJobID names the statement.extract job that reads the import.
func (r *statementImportRepo) SetJobID(ctx context.Context, id uuid.UUID, jobID uuid.UUID) error {
	tag, err := r.Executor(ctx).Exec(ctx,
		`UPDATE statement_imports SET job_id = $2, updated_at = NOW() WHERE id = $1`, id, jobID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errNoRows
	}
	return nil
}

func (r *statementImportRepo) Restart(ctx context.Context, budgetId uuid.UUID, id uuid.UUID) error {
	tag, err := r.Executor(ctx).Exec(ctx, `
		UPDATE statement_imports
		SET status = 'processing', error = NULL, pages_processed = 0, updated_at = NOW()
		WHERE budget_id = $1 AND id = $2 AND deleted = FALSE AND status = 'failed'`,
		budgetId, id,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errNoRows
	}
	return nil
}

func (r *statementImportRepo) UpdateSections(
	ctx context.Context,
	budgetId uuid.UUID,
	id uuid.UUID,
	version int64,
	sections []model.StatementSection,
) error {
	body, err := json.Marshal(nonNilSections(sections))
	if err != nil {
		return err
	}
	tag, err := r.Executor(ctx).Exec(ctx, `
		UPDATE statement_imports SET sections = $3, updated_at = NOW(), version = version + 1
		WHERE budget_id = $1 AND id = $2 AND deleted = FALSE AND version = $4`,
		budgetId, id, body, version,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		var exists bool
		if err := r.Executor(ctx).QueryRow(ctx, `
			SELECT EXISTS (SELECT 1 FROM statement_imports WHERE budget_id = $1 AND id = $2 AND deleted = FALSE)`,
			budgetId, id,
		).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return repository.ErrStale
		}
		return errNoRows
	}
	return nil
}

func (r *statementImportRepo) Delete(ctx context.Context, budgetId uuid.UUID, id uuid.UUID) error {
	// Clearing the text and the file's key with the soft delete: they are a
	// full account history. The caller deletes the file itself.
	tag, err := r.Executor(ctx).Exec(ctx, `
		UPDATE statement_imports
		SET deleted = TRUE, source_text = '', file_path = '', sections = '[]'::jsonb, updated_at = NOW()
		WHERE budget_id = $1 AND id = $2 AND deleted = FALSE AND ($3::uuid[] IS NULL OR imported_by=ANY($3))`,
		budgetId, id, utils.OriginalReaders(ctx),
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errNoRows
	}
	return nil
}

func (r *statementImportRepo) FailInterrupted(ctx context.Context, message string) (int64, error) {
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

func nonNilSections(sections []model.StatementSection) []model.StatementSection {
	if sections == nil {
		return []model.StatementSection{}
	}
	return sections
}
