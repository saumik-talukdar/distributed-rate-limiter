package limiter

import (
	"context"
	"math"
	"time"

	"github.com/saumik-talukdar/distributed-rate-limiter/internal/storage"
)

type TokenBucket struct {
	store  storage.Store
	config Config
	clock  Clock
}

func NewTokenBucket(
	store storage.Store,
	config Config,
	clock Clock,
) (*TokenBucket, error) {

	if store == nil {
		return nil, ErrNilStore
	}

	if clock == nil {
		return nil, ErrNilClock
	}

	if config.Capacity <= 0 ||
		math.IsNaN(config.Capacity) ||
		math.IsInf(config.Capacity, 0) {
		return nil, ErrInvalidCapacity
	}

	if config.RefillRate <= 0 ||
		math.IsNaN(config.RefillRate) ||
		math.IsInf(config.RefillRate, 0) {
		return nil, ErrInvalidRefillRate
	}

	return &TokenBucket{
		store:  store,
		config: config,
		clock:  clock,
	}, nil
}

// Allow determines whether a request can consume one token.
func (tb *TokenBucket) Allow(
	ctx context.Context,
	key string,
) (Decision, error) {

	var decision Decision

	err := tb.store.Update(
		ctx,
		key,
		func(state storage.BucketState) (storage.BucketState, error) {

			now := tb.clock.Now()

			// A new bucket starts with its full capacity.
			if state.LastRefill.IsZero() {
				state.Tokens = tb.config.Capacity
				state.LastRefill = now
			}

			// Calculate elapsed time since the last refill.
			elapsed := now.Sub(state.LastRefill)

			// Calculate replenished tokens.
			if elapsed > 0 {
				refilled := elapsed.Seconds() * tb.config.RefillRate

				state.Tokens = math.Min(
					tb.config.Capacity,
					state.Tokens+refilled,
				)

				state.LastRefill = now
			}

			// Consume one token if available.
			if state.Tokens >= 1 {
				state.Tokens--

				decision = Decision{
					Allowed:   true,
					Remaining: state.Tokens,
				}

				return state, nil
			}

			// Calculate how long until one token becomes available.
			missingTokens := 1 - state.Tokens
			waitSeconds := missingTokens / tb.config.RefillRate

			decision = Decision{
				Allowed:   false,
				Remaining: state.Tokens,
				RetryAfter: time.Duration(
					math.Ceil(waitSeconds * float64(time.Second)),
				),
			}

			return state, nil
		},
	)

	if err != nil {
		return Decision{}, err
	}

	return decision, nil
}
