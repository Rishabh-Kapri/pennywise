package postgres

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type statementImportRepo struct {
	statementImportStore
	statementImportProgress
}

// statementImportStore holds the imported files and what was read from them.
type statementImportStore struct {
	BaseRepository
}

func NewStatementImportRepository(pool *pgxpool.Pool) repository.StatementImportRepository {
	base := NewBaseRepository(pool)
	return &statementImportRepo{statementImportStore{base}, statementImportProgress{base}}
}

const statementImportColumns = `
	id, budget_id, file_name, file_hash, status, error, job_id, page_count, pages_processed,
	default_account_id, sections, dropped_rows, source_text, file_path, created_at, updated_at, version, imported_by`

func scanStatementImport(row pgx.CollectableRow) (model.StatementImport, error) {
	imp, err := byName[model.StatementImport](row)
	if imp.Sections == nil {
		imp.Sections = []model.StatementSection{}
	}
	for _, s := range imp.Sections {
		imp.RowCount += len(s.Rows)
	}
	imp.HasFile = imp.FilePath != ""
	return imp, err
}

func (r *statementImportStore) Create(ctx context.Context, imp model.StatementImport) (*model.StatementImport, error) {
	// The caller may pick the ID, so a job queued first can already name it.
	if imp.ID == uuid.Nil {
		imp.ID = uuid.New()
	}
	return queryOne(ctx, r, scanStatementImport, `
		INSERT INTO statement_imports (
			id, budget_id, file_name, file_hash, status, page_count, default_account_id, sections, source_text,
			job_id, file_path, imported_by
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, COALESCE($12,(SELECT user_id FROM budgets WHERE id=$2)))
		RETURNING `+statementImportColumns,
		imp.ID, imp.BudgetID, imp.FileName, imp.FileHash, imp.Status, imp.PageCount, imp.DefaultAccountID,
		nonNilSections(imp.Sections), imp.SourceText, imp.JobID, imp.FilePath, imp.ImportedBy)
}

func (r *statementImportStore) GetByID(ctx context.Context, budgetId uuid.UUID, id uuid.UUID) (*model.StatementImport, error) {
	return queryOne(ctx, r, scanStatementImport, `
		SELECT `+statementImportColumns+`
		FROM statement_imports
		WHERE budget_id = $1 AND id = $2 AND deleted = FALSE AND ($3::uuid[] IS NULL OR imported_by=ANY($3))`,
		budgetId, id, utils.OriginalReaders(ctx))
}

func (r *statementImportStore) FindByHash(ctx context.Context, budgetId uuid.UUID, hash string) (*model.StatementImport, error) {
	imp, err := queryOne(ctx, r, scanStatementImport, `
		SELECT `+statementImportColumns+`
		FROM statement_imports
		WHERE budget_id = $1 AND file_hash = $2 AND deleted = FALSE AND status <> 'failed'
		ORDER BY created_at DESC
		LIMIT 1`, budgetId, hash)
	return imp, orNotFound(err, nil)
}

func (r *statementImportStore) ClaimOriginal(ctx context.Context, b, id uuid.UUID, hash string, u uuid.UUID) error {
	return r.execOne(ctx, repository.ErrNotFound, `UPDATE statement_imports SET imported_by=$4
 WHERE budget_id=$1 AND id=$2 AND file_hash=$3 AND imported_by IS NULL AND NOT deleted`, b, id, hash, u)
}

// LockFileHash implements [repository.StatementImportRepository].
func (r *statementImportStore) LockFileHash(ctx context.Context, budgetId uuid.UUID, hash string) error {
	return r.exec(ctx,
		`SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "statement|"+budgetId.String()+"|"+hash,
	)
}

func (r *statementImportStore) List(ctx context.Context, budgetId uuid.UUID, limit int) ([]model.StatementImport, error) {
	return queryList(ctx, r, scanStatementImport, `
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
		budgetId, limit, utils.OriginalReaders(ctx))
}

func (r *statementImportStore) UpdateSections(
	ctx context.Context,
	budgetId uuid.UUID,
	id uuid.UUID,
	version int64,
	sections []model.StatementSection,
) error {
	updated, err := r.execChanged(ctx, `
		UPDATE statement_imports SET sections = $3, updated_at = NOW(), version = version + 1
		WHERE budget_id = $1 AND id = $2 AND deleted = FALSE AND version = $4`,
		budgetId, id, nonNilSections(sections), version)
	if err != nil || updated {
		return err
	}
	exists, err := queryValue[bool](ctx, r,
		`SELECT EXISTS (SELECT 1 FROM statement_imports WHERE budget_id = $1 AND id = $2 AND deleted = FALSE)`,
		budgetId, id)
	if err != nil {
		return err
	}
	if exists {
		return repository.ErrStale
	}
	return errNoRows
}

func (r *statementImportStore) Delete(ctx context.Context, budgetId uuid.UUID, id uuid.UUID) error {
	// Clearing the text and the file's key with the soft delete: they are a
	// full account history. The caller deletes the file itself.
	return r.execOne(ctx, errNoRows, `
		UPDATE statement_imports
		SET deleted = TRUE, source_text = '', file_path = '', sections = '[]'::jsonb, updated_at = NOW()
		WHERE budget_id = $1 AND id = $2 AND deleted = FALSE AND ($3::uuid[] IS NULL OR imported_by=ANY($3))`,
		budgetId, id, utils.OriginalReaders(ctx),
	)
}

func nonNilSections(sections []model.StatementSection) []model.StatementSection {
	if sections == nil {
		return []model.StatementSection{}
	}
	return sections
}
