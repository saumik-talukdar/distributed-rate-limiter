package storage

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestMemoryStore_Update_NewBucket(t *testing.T) {
	store := NewMemoryStore()

	err := store.Update(
		context.Background(),
		"user:1",
		func(state BucketState) (BucketState, error) {
			if state.Tokens != 0 {
				t.Errorf("expected zero tokens, got %f", state.Tokens)
			}

			return state, nil
		},
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestMemoryStore_Update_PersistsState(t *testing.T) {
	store := NewMemoryStore()

	expected := BucketState{
		Tokens:     5,
		LastRefill: time.Now(),
	}

	err := store.Update(
		context.Background(),
		"user:1",
		func(state BucketState) (BucketState, error) {
			return expected, nil
		},
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	err = store.Update(
		context.Background(),
		"user:1",
		func(state BucketState) (BucketState, error) {
			if state.Tokens != expected.Tokens {
				t.Errorf(
					"expected %f tokens, got %f",
					expected.Tokens,
					state.Tokens,
				)
			}

			if !state.LastRefill.Equal(expected.LastRefill) {
				t.Errorf("unexpected LastRefill: got %v, want %v",
					state.LastRefill,
					expected.LastRefill,
				)
			}

			return state, nil
		},
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestMemoryStore_Update_CallbackError(t *testing.T) {
	store := NewMemoryStore()

	expected := BucketState{
		Tokens: 5,
	}

	err := store.Update(
		context.Background(),
		"user:1",
		func(state BucketState) (BucketState, error) {
			return expected, nil
		},
	)

	if err != nil {
		t.Fatalf("failed to initialize bucket: %v", err)
	}

	expectedErr := errors.New("update failed")

	err = store.Update(
		context.Background(),
		"user:1",
		func(state BucketState) (BucketState, error) {
			state.Tokens = 0
			return state, expectedErr
		},
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected %v, got %v", expectedErr, err)
	}

	err = store.Update(
		context.Background(),
		"user:1",
		func(state BucketState) (BucketState, error) {
			if state.Tokens != expected.Tokens {
				t.Errorf(
					"state changed after failed update: expected %f, got %f",
					expected.Tokens,
					state.Tokens,
				)
			}

			return state, nil
		},
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestMemoryStore_Update_CanceledContext(t *testing.T) {
	store := NewMemoryStore()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := store.Update(
		ctx,
		"user:1",
		func(state BucketState) (BucketState, error) {
			t.Error("callback should not execute for canceled context")
			return state, nil
		},
	)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestMemoryStore_Update_ConcurrentAccess(t *testing.T) {
	store := NewMemoryStore()

	const (
		initialTokens = 1
		goroutines    = 100
	)

	ctx := context.Background()
	key := "user:1"

	// Initialize the bucket with one available token.
	err := store.Update(ctx, key, func(state BucketState) (BucketState, error) {
		state.Tokens = initialTokens
		return state, nil
	})

	if err != nil {
		t.Fatalf("failed to initialize bucket: %v", err)
	}

	var (
		wg             sync.WaitGroup
		successfulUses atomic.Int64
	)

	for range goroutines {
		wg.Add(1)

		go func() {
			defer wg.Done()

			err := store.Update(ctx, key, func(state BucketState) (BucketState, error) {
				if state.Tokens < 1 {
					return state, errors.New("insufficient tokens")
				}

				state.Tokens--
				return state, nil
			})

			if err == nil {
				successfulUses.Add(1)
			}
		}()
	}

	wg.Wait()

	if got := successfulUses.Load(); got != initialTokens {
		t.Errorf(
			"expected exactly %d successful token consumption, got %d",
			initialTokens,
			got,
		)
	}

	// Verify that the final state is consistent.
	err = store.Update(ctx, key, func(state BucketState) (BucketState, error) {
		if state.Tokens != 0 {
			t.Errorf("expected zero remaining tokens, got %f", state.Tokens)
		}

		return state, nil
	})

	if err != nil {
		t.Fatalf("failed to verify final state: %v", err)
	}
}

func TestMemoryStore_Update_ConcurrentDifferentKeys(t *testing.T) {
	store := NewMemoryStore()

	const goroutines = 1000

	var wg sync.WaitGroup

	for i := range goroutines {
		wg.Add(1)

		go func(id int) {
			defer wg.Done()

			key := fmt.Sprintf("user:%d", id)

			err := store.Update(
				context.Background(),
				key,
				func(state BucketState) (BucketState, error) {
					state.Tokens = 10
					return state, nil
				},
			)

			if err != nil {
				t.Errorf("failed to update %s: %v", key, err)
			}
		}(i)
	}

	wg.Wait()

	// Verify all bucket states.
	for i := range goroutines {
		key := fmt.Sprintf("user:%d", i)

		err := store.Update(
			context.Background(),
			key,
			func(state BucketState) (BucketState, error) {
				if state.Tokens != 10 {
					t.Errorf(
						"key %s: expected 10 tokens, got %f",
						key,
						state.Tokens,
					)
				}

				return state, nil
			},
		)

		if err != nil {
			t.Errorf("failed to verify %s: %v", key, err)
		}
	}
}
