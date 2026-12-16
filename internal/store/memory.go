package store

import (
	"context"
	"sync"
)

// Memory is an in-process Store for tests and local experiments.
type Memory struct {
	mu     sync.RWMutex
	byCode map[string]string
	byHash map[string]string
}

// NewMemory returns an empty in-memory store.
func NewMemory() *Memory {
	return &Memory{byCode: map[string]string{}, byHash: map[string]string{}}
}

// Create implements Store.
func (m *Memory) Create(_ context.Context, code, target string, hash []byte) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if existing, ok := m.byHash[string(hash)]; ok {
		return existing, nil
	}
	if _, taken := m.byCode[code]; taken {
		return "", ErrCodeConflict
	}
	m.byCode[code] = target
	m.byHash[string(hash)] = code
	return code, nil
}

// Get implements Store.
func (m *Memory) Get(_ context.Context, code string) (string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	target, ok := m.byCode[code]
	if !ok {
		return "", ErrNotFound
	}
	return target, nil
}

// Ping implements Store.
func (m *Memory) Ping(context.Context) error { return nil }
