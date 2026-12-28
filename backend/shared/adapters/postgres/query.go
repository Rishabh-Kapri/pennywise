package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// executor is any repository: it runs on the transaction in ctx, or the pool.
type executor interface {
	exec(ctx context.Context, sql string, args ...any) error
	Executor(ctx context.Context) DBTX
}

// byName scans a row into a struct by column name, ignoring case and
// underscores (transfer_payee_id fills TransferPayeeID). Name computed columns
// with AS. A column without a field is an error; a field without a column keeps
// its zero value.
func byName[T any](row pgx.CollectableRow) (T, error) {
	return pgx.RowToStructByNameLax[T](row)
}

// queryAll returns every row, or nil when there are none.
func queryAll[T any](
	ctx context.Context, r executor, scan pgx.RowToFunc[T], sql string, args ...any,
) ([]T, error) {
	rows, err := r.Executor(ctx).Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.AppendRows([]T(nil), rows, scan)
}

// queryList is queryAll with an empty slice instead of nil, for results that
// must be [] and not null in JSON.
func queryList[T any](
	ctx context.Context, r executor, scan pgx.RowToFunc[T], sql string, args ...any,
) ([]T, error) {
	all, err := queryAll(ctx, r, scan, sql, args...)
	if err == nil && all == nil {
		all = []T{}
	}
	return all, err
}

// queryOne returns the first row, or an error matching repository.ErrNotFound.
func queryOne[T any](
	ctx context.Context, r executor, scan pgx.RowToFunc[T], sql string, args ...any,
) (*T, error) {
	rows, err := r.Executor(ctx).Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	one, err := pgx.CollectOneRow(rows, scan)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, notFound(err)
	}
	if err != nil {
		return nil, err
	}
	return &one, nil
}

// queryValue reads a single column of a single row.
func queryValue[T any](ctx context.Context, r executor, sql string, args ...any) (T, error) {
	var value T
	err := r.Executor(ctx).QueryRow(ctx, sql, args...).Scan(&value)
	return value, err
}

func (r *BaseRepository) exec(ctx context.Context, sql string, args ...any) error {
	_, err := r.Executor(ctx).Exec(ctx, sql, args...)
	return err
}

// execChanged runs a write and reports whether it touched any row.
func (r *BaseRepository) execChanged(ctx context.Context, sql string, args ...any) (bool, error) {
	tag, err := r.Executor(ctx).Exec(ctx, sql, args...)
	return err == nil && tag.RowsAffected() > 0, err
}

// execOne runs a write that must touch a row; missing is the error when it
// doesn't.
func (r *BaseRepository) execOne(ctx context.Context, missing error, sql string, args ...any) error {
	changed, err := r.execChanged(ctx, sql, args...)
	if err == nil && !changed {
		return missing
	}
	return err
}

func isUniqueViolation(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505"
}

// orNotFound replaces a not-found err with missing and leaves the rest alone.
func orNotFound(err, missing error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return missing
	}
	return err
}

// queryMap reads two columns, a key and its value.
func queryMap[K comparable, V any](
	ctx context.Context, r executor, sql string, args ...any,
) (map[K]V, error) {
	rows, err := r.Executor(ctx).Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	var (
		key   K
		value V
		all   = map[K]V{}
	)
	_, err = pgx.ForEachRow(rows, []any{&key, &value}, func() error {
		all[key] = value
		return nil
	})
	return all, err
}
