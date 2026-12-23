package postgres

import (
	"context"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func ConnectWithURL(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	if databaseURL == "" {
		return nil, errs.New(errs.CodeInvalidArgument, "database URL cannot be empty")
	}

	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, errs.Wrap(errs.CodeInvalidArgument, "invalid database URL", err)
	}
	config.ConnConfig.Tracer = dbTracer{}
	// Queries over the loan views take milliseconds to run and seconds to
	// compile, and nothing here runs long enough to earn that back.
	config.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		_, err := conn.Exec(ctx, "SET jit=off")
		return err
	}

	dbpool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, errs.Wrap(errs.CodeHTTPClientError, "Unable to connect to database", err)
	}

	if err := dbpool.Ping(ctx); err != nil {
		return nil, errs.Wrap(errs.CodeHTTPClientError, "Unable to ping database", err)
	}

	return dbpool, nil
}
