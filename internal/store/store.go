// Package store persists short URLs.
package store

import (
	"context"
	"errors"
)

var (
	// ErrNotFound means no URL exists for the code.
	ErrNotFound = errors.New("short url not found")
	// ErrCodeConflict means the code is already used by a different URL.
	ErrCodeConflict = errors.New("short code already in use")
)

// Store is the persistence contract used by the shortener service.
type Store interface {
	// Create stores target under code. If target (by hash) already exists,
	// the existing code is returned instead. Returns ErrCodeConflict when
	// code is taken by another URL.
	Create(ctx context.Context, code, target string, hash []byte) (string, error)
	// Get returns the target URL for code, or ErrNotFound.
	Get(ctx context.Context, code string) (string, error)
	// Ping checks connectivity.
	Ping(ctx context.Context) error
}
