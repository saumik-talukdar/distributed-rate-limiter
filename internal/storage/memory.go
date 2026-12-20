package storage

import (
	"context"
	"hash/fnv"
	"sync"
)

const shardCount = 256

type memoryShard struct {
	mu      sync.Mutex
	buckets map[string]BucketState
}

// MemoryStore implements Store using sharded in-memory storage.
type MemoryStore struct {
	shards [shardCount]memoryShard
}

// NewMemoryStore creates a new sharded in-memory store.
func NewMemoryStore() *MemoryStore {
	store := &MemoryStore{}

	for i := range store.shards {
		store.shards[i].buckets = make(map[string]BucketState)
	}

	return store
}

// getShard returns the shard responsible for a given key.
func (m *MemoryStore) getShard(key string) *memoryShard {
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(key))

	index := hash.Sum32() % shardCount

	return &m.shards[index]
}

// Update atomically reads, modifies, and stores a bucket state.
func (m *MemoryStore) Update(
	ctx context.Context,
	key string,
	fn func(BucketState) (BucketState, error),
) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	shard := m.getShard(key)

	shard.mu.Lock()
	defer shard.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return err
	}

	current := shard.buckets[key]

	updated, err := fn(current)
	if err != nil {
		return err
	}

	shard.buckets[key] = updated

	return nil
}
