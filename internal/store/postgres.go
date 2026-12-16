package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Postgres is a Store backed by PostgreSQL.
type Postgres struct {
	pool *pgxpool.Pool
}

// NewPostgres wraps an existing pool.
func NewPostgres(pool *pgxpool.Pool) *Postgres { return &Postgres{pool: pool} }

// Create implements Store. A no-op update on url_hash conflict lets RETURNING
// yield the existing code atomically, so concurrent duplicate requests agree.
func (p *Postgres) Create(ctx context.Context, code, target string, hash []byte) (string, error) {
	const q = `
INSERT INTO urls (code, target_url, url_hash) VALUES ($1, $2, $3)
ON CONFLICT (url_hash) DO UPDATE SET url_hash = EXCLUDED.url_hash
RETURNING code`
	var got string
	err := p.pool.QueryRow(ctx, q, code, target, hash).Scan(&got)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "urls_pkey" {
			return "", ErrCodeConflict
		}
		return "", fmt.Errorf("insert url: %w", err)
	}
	return got, nil
}

// Get implements Store.
func (p *Postgres) Get(ctx context.Context, code string) (string, error) {
	var target string
	err := p.pool.QueryRow(ctx, `SELECT target_url FROM urls WHERE code = $1`, code).Scan(&target)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("select url: %w", err)
	}
	return target, nil
}

// Ping implements Store.
func (p *Postgres) Ping(ctx context.Context) error { return p.pool.Ping(ctx) }
