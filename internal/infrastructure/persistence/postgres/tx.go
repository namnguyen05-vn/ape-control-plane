package postgres

import (
	"context"
	"errors"

	"ape-control-plane/internal/application/port"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	pgForeignKeyViolation = "23503"
	pgUniqueViolation     = "23505"
)

type txContextKey struct{}

// Transactor executes operations within a PostgreSQL transaction stored in ctx.
type Transactor struct {
	pool *pgxpool.Pool
}

var _ port.Transactor = (*Transactor)(nil)

// NewTransactor creates a Transactor backed by pool.
func NewTransactor(pool *pgxpool.Pool) *Transactor {
	return &Transactor{pool: pool}
}

// WithinTx executes fn inside a transaction, reusing any active transaction in ctx.
func (t *Transactor) WithinTx(ctx context.Context, fn func(ctx context.Context) error) error {
	if _, ok := ctx.Value(txContextKey{}).(pgx.Tx); ok {
		return fn(ctx)
	}
	return pgx.BeginFunc(ctx, t.pool, func(tx pgx.Tx) error {
		return fn(context.WithValue(ctx, txContextKey{}, tx))
	})
}

func querierFromContext(ctx context.Context, fallback querier) querier {
	if tx, ok := ctx.Value(txContextKey{}).(pgx.Tx); ok && tx != nil {
		return tx
	}
	return fallback
}

func isUniqueViolation(err error, constraintName string) bool {
	return isPGError(err, pgUniqueViolation, constraintName)
}

func isForeignKeyViolation(err error, constraintName string) bool {
	return isPGError(err, pgForeignKeyViolation, constraintName)
}

func isPGError(err error, code, constraintName string) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != code {
		return false
	}
	return constraintName == "" || pgErr.ConstraintName == constraintName
}

func nullableUUID(id string) *string {
	if id == "" {
		return nil
	}
	return &id
}

func tableExists(ctx context.Context, q querier, tableName string) (bool, error) {
	var exists bool
	err := q.QueryRow(ctx, `SELECT to_regclass($1) IS NOT NULL`, tableName).Scan(&exists)
	return exists, err
}
