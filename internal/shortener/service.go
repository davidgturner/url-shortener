// Package shortener contains URL validation, code generation and the
// shorten/resolve use cases.
package shortener

import (
	"context"
	"errors"
	"fmt"

	"github.com/davidgturner/url-shortener/internal/store"
)

// maxCodeAttempts bounds retries when a random code collides.
const maxCodeAttempts = 5

// ErrNotFound is returned by Resolve for unknown or malformed codes.
var ErrNotFound = store.ErrNotFound

// Service implements shortening and resolution on top of a Store.
type Service struct {
	store    store.Store
	selfHost string
	newCode  func(int) (string, error)
}

// NewService builds a Service. selfHost is this service's public host
// (from BASE_URL); URLs pointing at it are rejected.
func NewService(s store.Store, selfHost string) *Service {
	return &Service{store: s, selfHost: selfHost, newCode: NewCode}
}

// Shorten validates target and returns its code, reusing an existing code
// when the same URL was shortened before.
func (s *Service) Shorten(ctx context.Context, target string) (code, normalized string, err error) {
	normalized, err = NormalizeURL(target, s.selfHost)
	if err != nil {
		return "", "", err
	}
	hash := HashURL(normalized)
	for range maxCodeAttempts {
		candidate, err := s.newCode(CodeLength)
		if err != nil {
			return "", "", err
		}
		code, err = s.store.Create(ctx, candidate, normalized, hash)
		if errors.Is(err, store.ErrCodeConflict) {
			continue
		}
		if err != nil {
			return "", "", err
		}
		return code, normalized, nil
	}
	return "", "", fmt.Errorf("could not allocate a unique code after %d attempts", maxCodeAttempts)
}

// Resolve returns the target URL for code.
func (s *Service) Resolve(ctx context.Context, code string) (string, error) {
	if !ValidCode(code) {
		return "", ErrNotFound
	}
	return s.store.Get(ctx, code)
}

// Ready reports whether the backing store is reachable.
func (s *Service) Ready(ctx context.Context) error { return s.store.Ping(ctx) }
