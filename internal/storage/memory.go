package storage

import (
	"context"
	"sync"
)

type MemoryStore struct {
	mu      sync.RWMutex
	buckets map[string]BucketState
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		buckets: make(map[string]BucketState),
	}
}

func (m *MemoryStore) Update(
	ctx context.Context,
	key string,
	fn func(BucketState) (BucketState, error),
) error {

	if err := ctx.Err(); err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	current := m.buckets[key]

	updated, err := fn(current)
	if err != nil {
		return err
	}

	m.buckets[key] = updated

	return nil
}
