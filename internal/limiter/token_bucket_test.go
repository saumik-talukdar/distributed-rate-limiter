package limiter

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/saumik-talukdar/distributed-rate-limiter/internal/storage"
)

type fakeClock struct {
	now time.Time
}

func newFakeClock() *fakeClock {
	return &fakeClock{
		now: time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC),
	}
}

func (f *fakeClock) Now() time.Time {
	return f.now
}

func (f *fakeClock) Advance(duration time.Duration) {
	f.now = f.now.Add(duration)
}

func newTestLimiter(t *testing.T, config Config, clock Clock) *TokenBucket {
	t.Helper()

	store := storage.NewMemoryStore()

	limiter, err := NewTokenBucket(store, config, clock)
	if err != nil {
		t.Fatalf("failed to create token bucket: %v", err)
	}

	return limiter
}

func TestNewTokenBucket_InvalidConfiguration(t *testing.T) {
	clock := newFakeClock()
	store := storage.NewMemoryStore()

	tests := []struct {
		name    string
		config  Config
		wantErr error
	}{
		{
			name:    "zero capacity",
			config:  Config{Capacity: 0, RefillRate: 1},
			wantErr: ErrInvalidCapacity,
		},
		{
			name:    "negative capacity",
			config:  Config{Capacity: -1, RefillRate: 1},
			wantErr: ErrInvalidCapacity,
		},
		{
			name:    "zero refill rate",
			config:  Config{Capacity: 10, RefillRate: 0},
			wantErr: ErrInvalidRefillRate,
		},
		{
			name:    "negative refill rate",
			config:  Config{Capacity: 10, RefillRate: -1},
			wantErr: ErrInvalidRefillRate,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewTokenBucket(store, tt.config, clock)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("expected error %v, got %v", tt.wantErr, err)
			}
		})
	}
}

func TestNewTokenBucket_NilDependencies(t *testing.T) {
	clock := newFakeClock()
	config := Config{Capacity: 10, RefillRate: 1}

	t.Run("nil store", func(t *testing.T) {
		_, err := NewTokenBucket(nil, config, clock)

		if !errors.Is(err, ErrNilStore) {
			t.Fatalf("expected %v, got %v", ErrNilStore, err)
		}
	})

	t.Run("nil clock", func(t *testing.T) {
		_, err := NewTokenBucket(storage.NewMemoryStore(), config, nil)

		if !errors.Is(err, ErrNilClock) {
			t.Fatalf("expected %v, got %v", ErrNilClock, err)
		}
	})
}

func TestTokenBucket_Allow_InitialCapacity(t *testing.T) {
	clock := newFakeClock()

	limiter := newTestLimiter(t, Config{
		Capacity:   3,
		RefillRate: 1,
	}, clock)

	ctx := context.Background()

	for i := range 3 {
		decision, err := limiter.Allow(ctx, "user:1")

		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if !decision.Allowed {
			t.Fatalf("request %d should be allowed", i+1)
		}

		expectedRemaining := float64(2 - i)

		if decision.Remaining != expectedRemaining {
			t.Errorf(
				"expected remaining %f, got %f",
				expectedRemaining,
				decision.Remaining,
			)
		}
	}
}

func TestTokenBucket_Allow_RejectsWhenEmpty(t *testing.T) {
	clock := newFakeClock()

	limiter := newTestLimiter(t, Config{
		Capacity:   1,
		RefillRate: 1,
	}, clock)

	ctx := context.Background()

	_, err := limiter.Allow(ctx, "user:1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	decision, err := limiter.Allow(ctx, "user:1")

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if decision.Allowed {
		t.Error("expected request to be rejected")
	}

	if decision.Remaining != 0 {
		t.Errorf("expected zero remaining tokens, got %f", decision.Remaining)
	}

	if decision.RetryAfter != time.Second {
		t.Errorf(
			"expected retry after %v, got %v",
			time.Second,
			decision.RetryAfter,
		)
	}
}

func TestTokenBucket_Allow_RefillsTokens(t *testing.T) {
	clock := newFakeClock()

	limiter := newTestLimiter(t, Config{
		Capacity:   2,
		RefillRate: 1,
	}, clock)

	ctx := context.Background()

	// Consume the initial two tokens.
	for range 2 {
		decision, err := limiter.Allow(ctx, "user:1")

		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if !decision.Allowed {
			t.Fatal("initial request should be allowed")
		}
	}

	// The bucket is now empty.
	decision, err := limiter.Allow(ctx, "user:1")

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if decision.Allowed {
		t.Fatal("request should be rejected before refill")
	}

	// Advance time by one second.
	clock.Advance(time.Second)

	decision, err = limiter.Allow(ctx, "user:1")

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !decision.Allowed {
		t.Error("request should be allowed after refill")
	}

	if decision.Remaining != 0 {
		t.Errorf("expected zero remaining tokens, got %f", decision.Remaining)
	}
}

func TestTokenBucket_Allow_RefillDoesNotExceedCapacity(t *testing.T) {
	clock := newFakeClock()

	limiter := newTestLimiter(t, Config{
		Capacity:   2,
		RefillRate: 1,
	}, clock)

	// Wait long enough to theoretically generate many tokens.
	clock.Advance(10 * time.Second)

	decision, err := limiter.Allow(context.Background(), "user:1")

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !decision.Allowed {
		t.Fatal("request should be allowed")
	}

	// Capacity is 2. One token is consumed, leaving 1.
	if decision.Remaining != 1 {
		t.Errorf("expected 1 remaining token, got %f", decision.Remaining)
	}
}

func TestTokenBucket_Allow_IndependentKeys(t *testing.T) {
	clock := newFakeClock()

	limiter := newTestLimiter(t, Config{
		Capacity:   1,
		RefillRate: 1,
	}, clock)

	ctx := context.Background()

	first, err := limiter.Allow(ctx, "user:1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !first.Allowed {
		t.Fatal("first user should be allowed")
	}

	// Exhausting user:1 must not affect user:2.
	second, err := limiter.Allow(ctx, "user:2")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !second.Allowed {
		t.Fatal("second user should have an independent bucket")
	}
}

func TestTokenBucket_Allow_CanceledContext(t *testing.T) {
	clock := newFakeClock()

	limiter := newTestLimiter(t, Config{
		Capacity:   1,
		RefillRate: 1,
	}, clock)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := limiter.Allow(ctx, "user:1")

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestTokenBucket_Allow_PartialRefill(t *testing.T) {
	clock := newFakeClock()

	limiter := newTestLimiter(t, Config{
		Capacity:   1,
		RefillRate: 2,
	}, clock)

	ctx := context.Background()

	// Consume the initial token.
	_, err := limiter.Allow(ctx, "user:1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// At 2 tokens/second, 250ms generates 0.5 tokens.
	clock.Advance(250 * time.Millisecond)

	decision, err := limiter.Allow(ctx, "user:1")

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if decision.Allowed {
		t.Fatal("0.5 tokens should not allow a request")
	}

	if decision.Remaining != 0.5 {
		t.Errorf("expected 0.5 tokens, got %f", decision.Remaining)
	}

	if decision.RetryAfter != 250*time.Millisecond {
		t.Errorf(
			"expected retry after 250ms, got %v",
			decision.RetryAfter,
		)
	}
}
