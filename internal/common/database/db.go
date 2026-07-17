package database

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PoolTxStarter implements TransactionStarter for pgxpool.Pool.
type PoolTxStarter struct {
	Pool *pgxpool.Pool
}

// BeginTx starts a transaction using the pool.
func (p *PoolTxStarter) BeginTx(ctx context.Context, opts pgx.TxOptions) (pgx.Tx, error) {
	return p.Pool.BeginTx(ctx, opts)
}

func NewPoolTxStarter(pool *pgxpool.Pool) *PoolTxStarter {
	return &PoolTxStarter{pool}
}

// NewPool creates a new pgxpool.Pool from a connection string.
func NewPool(connString string) (*pgxpool.Pool, error) {
	config, err := pgxpool.ParseConfig(connString)
	if err != nil {
		return nil, fmt.Errorf("failed to parse connection string: %w", err)
	}

	// Tune pool settings
	config.MaxConns = 25
	config.MaxConnIdleTime = 5 * time.Minute

	pool, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		return nil, fmt.Errorf("failed to create pool: %w", err)
	}

	// Verify connectivity
	if err = pool.Ping(context.Background()); err != nil {
		pool.Close()
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	return pool, nil
}
