package middleware

import (
	"context"

	"github.com/saumik-talukdar/distributed-rate-limiter/internal/limiter"
)

// Limiter defines the rate-limiting behavior required by HTTP middleware.
type Limiter interface {
	Allow(ctx context.Context, key string) (limiter.Decision, error)
}
