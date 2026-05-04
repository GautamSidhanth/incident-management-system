package storage

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresStore struct {
	pool *pgxpool.Pool
}

func NewPostgresStore(connStr string) (*PostgresStore, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, connStr)
	if err != nil {
		return nil, fmt.Errorf("unable to create connection pool: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		return nil, fmt.Errorf("unable to ping database: %w", err)
	}

	return &PostgresStore{pool: pool}, nil
}

func (s *PostgresStore) InitSchema() error {
	ctx := context.Background()
	
	// Create work_items table
	_, err := s.pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS work_items (
			id SERIAL PRIMARY KEY,
			component_id VARCHAR(255) NOT NULL,
			state VARCHAR(50) NOT NULL,
			severity VARCHAR(50) NOT NULL,
			created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
		)
	`)
	if err != nil {
		return err
	}

	// Create rcas table
	_, err = s.pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS rcas (
			id SERIAL PRIMARY KEY,
			work_item_id INTEGER REFERENCES work_items(id),
			category VARCHAR(255) NOT NULL,
			fix_applied TEXT,
			prevention_steps TEXT,
			incident_start TIMESTAMP WITH TIME ZONE,
			incident_end TIMESTAMP WITH TIME ZONE,
			mttr_minutes FLOAT
		)
	`)
	return err
}

func (s *PostgresStore) GetPool() *pgxpool.Pool {
	return s.pool
}
