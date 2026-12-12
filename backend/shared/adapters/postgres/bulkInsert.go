package postgres

import (
	"context"
	"fmt"
	"strings"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type bulkInserter struct {
	BaseRepository
}

// NewBulkInserter returns a repository.BulkInserter backed by Postgres COPY.
func NewBulkInserter(pool *pgxpool.Pool) repository.BulkInserter {
	return &bulkInserter{BaseRepository: NewBaseRepository(pool)}
}

type copier interface {
	CopyFrom(ctx context.Context, table pgx.Identifier, columns []string, src pgx.CopyFromSource) (int64, error)
}

func (b *bulkInserter) BulkInsert(ctx context.Context, table string, columns []string, rows [][]any) (int64, error) {
	if len(rows) == 0 {
		return 0, nil
	}

	// PostgreSQL rejects COPY FROM for every table with row-level security,
	// including when the caller's policies allow every row. Use a regular
	// INSERT batch for those tables so callers can bulk-load inside DBTxn.Do
	// without bypassing RLS. Keep COPY for ordinary tables, where it is faster.
	executor := b.Executor(ctx)
	var hasRLS bool
	if err := executor.QueryRow(ctx,
		`SELECT COALESCE((SELECT relrowsecurity FROM pg_class WHERE oid = to_regclass($1)), false)`,
		table,
	).Scan(&hasRLS); err != nil {
		return 0, fmt.Errorf("check row-level security for %s: %w", table, err)
	}
	if hasRLS {
		return b.insertBatch(ctx, table, columns, rows)
	}

	var conn copier = b.DB
	if tx := txFromContext(ctx); tx != nil {
		conn = tx
	}
	return conn.CopyFrom(ctx, pgx.Identifier{table}, columns, pgx.CopyFromRows(rows))
}

func (b *bulkInserter) insertBatch(ctx context.Context, table string, columns []string, rows [][]any) (int64, error) {
	if len(rows)*len(columns) > 65535 {
		return 0, fmt.Errorf("bulk insert %s: %d values exceed PostgreSQL's 65535-parameter limit", table, len(rows)*len(columns))
	}
	quotedColumns := make([]string, len(columns))
	for i, column := range columns {
		quotedColumns[i] = pgx.Identifier{column}.Sanitize()
	}
	placeholders := make([]string, len(columns))
	for i := range columns {
		placeholders[i] = fmt.Sprintf("$%d", i+1)
	}
	values := make([]string, len(rows))
	args := make([]any, 0, len(rows)*len(columns))
	for rowIndex, row := range rows {
		if len(row) != len(columns) {
			return 0, fmt.Errorf("bulk insert %s: row has %d values for %d columns", table, len(row), len(columns))
		}
		rowPlaceholders := make([]string, len(columns))
		for columnIndex, value := range row {
			args = append(args, value)
			rowPlaceholders[columnIndex] = fmt.Sprintf("$%d", rowIndex*len(columns)+columnIndex+1)
		}
		values[rowIndex] = "(" + strings.Join(rowPlaceholders, ", ") + ")"
	}
	query := fmt.Sprintf("INSERT INTO %s (%s) VALUES %s",
		pgx.Identifier{table}.Sanitize(),
		strings.Join(quotedColumns, ", "),
		strings.Join(values, ", "),
	)
	result, err := b.Executor(ctx).Exec(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected(), nil
}
