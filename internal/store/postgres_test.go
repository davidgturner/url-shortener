package store

import (
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"log/slog"
	"os"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Integration tests run only when TEST_DATABASE_URL points at a disposable
// Postgres database (the tests truncate the urls table).
func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping Postgres integration tests")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	if err := Migrate(ctx, pool, log); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(ctx, pool, log); err != nil { // idempotent
		t.Fatalf("second migrate: %v", err)
	}
	if _, err := pool.Exec(ctx, `TRUNCATE urls`); err != nil {
		t.Fatal(err)
	}
	return pool
}

func hash(s string) []byte { h := sha256.Sum256([]byte(s)); return h[:] }

func TestPostgresCreateGet(t *testing.T) {
	ctx := context.Background()
	p := NewPostgres(testPool(t))

	code, err := p.Create(ctx, "abc1234", "https://go.dev", hash("https://go.dev"))
	if err != nil || code != "abc1234" {
		t.Fatalf("Create = %q, %v", code, err)
	}
	got, err := p.Get(ctx, "abc1234")
	if err != nil || got != "https://go.dev" {
		t.Fatalf("Get = %q, %v", got, err)
	}

	// Same URL, different candidate code: existing code is returned.
	code, err = p.Create(ctx, "zzz9999", "https://go.dev", hash("https://go.dev"))
	if err != nil || code != "abc1234" {
		t.Fatalf("dedupe Create = %q, %v; want abc1234", code, err)
	}

	// Different URL, taken code: conflict.
	if _, err := p.Create(ctx, "abc1234", "https://other.dev", hash("https://other.dev")); !errors.Is(err, ErrCodeConflict) {
		t.Fatalf("err = %v, want ErrCodeConflict", err)
	}

	if _, err := p.Get(ctx, "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestPostgresConcurrentDedupe(t *testing.T) {
	ctx := context.Background()
	p := NewPostgres(testPool(t))
	codes := make([]string, 10)
	var wg sync.WaitGroup
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, err := p.Create(ctx, "c"+string(rune('A'+i))+"00000", "https://same.dev", hash("https://same.dev"))
			if err != nil {
				t.Error(err)
			}
			codes[i] = c
		}()
	}
	wg.Wait()
	for _, c := range codes {
		if c != codes[0] {
			t.Fatalf("concurrent creates returned different codes: %v", codes)
		}
	}
}

func TestPostgresIndexes(t *testing.T) {
	pool := testPool(t)
	rows, err := pool.Query(context.Background(),
		`SELECT indexname FROM pg_indexes WHERE tablename = 'urls' ORDER BY indexname`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		names = append(names, n)
	}
	want := []string{"urls_pkey", "urls_url_hash_key"}
	if len(names) != len(want) || names[0] != want[0] || names[1] != want[1] {
		t.Fatalf("indexes = %v, want %v", names, want)
	}
}
