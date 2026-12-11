package bot

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// dbtx is the query surface shared by *pgxpool.Pool and pgx.Tx.
type dbtx interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// db is where the store's methods run: the transaction of a store made by
// inTx, else the pool.
func (s *PostgresStore) db() dbtx {
	if s.tx != nil {
		return s.tx
	}
	return s.pool
}

// inTx is a store whose methods that read through db() (products.Store,
// the billing intents) run on tx. It has no pool: a method that still reads
// s.pool panics instead of quietly taking a second connection while tx holds
// one (two per request wedge the pool under load). It is a method so tests
// reach it the way the store does.
func (s *PostgresStore) inTx(tx pgx.Tx) *PostgresStore {
	return &PostgresStore{tx: tx}
}

// xactLock takes the transaction-scoped advisory lock named key (held to
// commit or rollback).
func xactLock(ctx context.Context, tx pgx.Tx, key string) error {
	_, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtextextended($1, 0))`, key)
	return err
}
