package storage

import (
	"context"
	"time"
)

type BucketState struct {
	Tokens     float64
	LastRefill time.Time
}

type Store interface {
	Update(
		ctx context.Context,
		key string,
		fn func(BucketState) (BucketState, error),
	) error
}
