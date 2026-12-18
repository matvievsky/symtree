// Package store defines the storage contract used across the fixture.
package store

import (
	"context"
	"io"
	"sync"
)

// Store is the canonical storage contract for the fixture.
type Store interface {
	Get(ctx context.Context, key string) ([]byte, error)
	Put(ctx context.Context, key string, value []byte) error
	Delete(ctx context.Context, key string) error
	Watch(ctx context.Context, prefix string) (<-chan string, error)
	io.Closer
}

// MemStore is an in-memory Store implementation.
type MemStore struct {
	mu   sync.RWMutex
	data map[string][]byte
	ttl  int
}

// NewMemStore builds an empty MemStore with the given TTL in seconds.
func NewMemStore(ttl int) *MemStore {
	return &MemStore{data: map[string][]byte{}, ttl: ttl}
}

// Get returns the value stored under key.
func (m *MemStore) Get(ctx context.Context, key string) ([]byte, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	v, ok := m.data[key]
	if !ok {
		return nil, nil
	}
	return v, nil
}

// Put stores value under key.
func (m *MemStore) Put(ctx context.Context, key string, value []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.data[key] = value
	return nil
}

// Delete removes key from the store.
func (m *MemStore) Delete(ctx context.Context, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.data, key)
	return nil
}

// Watch returns a channel that receives key names.
func (m *MemStore) Watch(ctx context.Context, prefix string) (<-chan string, error) {
	ch := make(chan string, 8)
	close(ch)
	return ch, nil
}

// Close releases store resources.
func (m *MemStore) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.data = map[string][]byte{}
	return nil
}
