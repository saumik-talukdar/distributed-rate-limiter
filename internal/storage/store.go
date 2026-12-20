package storage

import (
	"context"
	"time"
)

type BucketState struct {
	Tokens     float64
	LastRefill time.Time
}

// Store defines atomic bucket state operations.
//
// Implementations must guarantee atomicity for each key.
// The callback must be deterministic and free of external side effects,
// because implementations using optimistic transactions may execute
// it more than once.
//
// If the callback returns an error, the state must remain unchanged.
type Store interface {
	Update(
		ctx context.Context,
		key string,
		fn func(BucketState) (BucketState, error),
	) error
}
