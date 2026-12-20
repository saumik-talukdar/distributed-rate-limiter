package limiter

import (
	"errors"
	"time"
)

var (
	ErrInvalidCapacity   = errors.New("capacity must be greater than zero")
	ErrInvalidRefillRate = errors.New("refill rate must be greater than zero")
	ErrNilStore          = errors.New("storage cannot be nil")
	ErrNilClock          = errors.New("clock cannot be nil")
)

// Config defines the token bucket configuration.
type Config struct {
	Capacity   float64
	RefillRate float64 // Tokens replenished per second.
}

// Decision represents the outcome of a rate-limit check.
type Decision struct {
	Allowed    bool
	Remaining  float64
	RetryAfter time.Duration
}
