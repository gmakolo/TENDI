package database

import (
	"context"
	"fmt"

	"github.com/gmakolo/tendi/internal/settings"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Pinger is the part of pgxpool used by the database health endpoint.
type Pinger interface {
	Ping(context.Context) error
}

// NewPool creates a PostgreSQL connection pool. pgx connects lazily; use Ping
// when the application needs to check that the database is reachable.
func NewPool(ctx context.Context, config settings.Database) (*pgxpool.Pool, error) {
	poolConfig, err := pgxpool.ParseConfig(config.ConnectionString())
	if err != nil {
		return nil, fmt.Errorf("parse database connection settings: %w", err)
	}
	poolConfig.MaxConns = config.MaxPoolSize

	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return nil, fmt.Errorf("create database connection pool: %w", err)
	}
	return pool, nil
}
