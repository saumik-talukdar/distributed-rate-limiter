package middleware

import (
	"fmt"
	"math"
	"net/http"
	"strconv"
)

type RateLimitMiddleware struct {
	limiter Limiter
	keyFunc KeyFunc
	limit   int
}

func NewRateLimitMiddleware(
	limiter Limiter,
	keyFunc KeyFunc,
	limit int,
) (*RateLimitMiddleware, error) {
	if limiter == nil {
		return nil, fmt.Errorf("limiter cannot be nil")
	}

	if keyFunc == nil {
		return nil, fmt.Errorf("key function cannot be nil")
	}

	if limit <= 0 {
		return nil, fmt.Errorf("rate limit must be greater than zero")
	}

	return &RateLimitMiddleware{
		limiter: limiter,
		keyFunc: keyFunc,
		limit:   limit,
	}, nil
}

func (m *RateLimitMiddleware) Handler(
	next http.Handler,
) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

		key, err := m.keyFunc(r)
		if err != nil || key == "" {
			http.Error(
				w,
				"Unable to identify client",
				http.StatusBadRequest,
			)
			return
		}

		decision, err := m.limiter.Allow(r.Context(), key)
		if err != nil {
			http.Error(
				w,
				"Rate limiter temporarily unavailable",
				http.StatusServiceUnavailable,
			)
			return
		}

		w.Header().Set(
			"X-RateLimit-Limit",
			strconv.Itoa(m.limit),
		)

		w.Header().Set(
			"X-RateLimit-Remaining",
			strconv.FormatFloat(decision.Remaining, 'f', -1, 64),
		)

		w.Header().Set(
			"Cache-Control",
			"no-store",
		)

		if !decision.Allowed {
			retryAfter := int64(math.Ceil(
				decision.RetryAfter.Seconds(),
			))

			if retryAfter < 1 {
				retryAfter = 1
			}

			w.Header().Set(
				"Retry-After",
				strconv.FormatInt(retryAfter, 10),
			)

			http.Error(
				w,
				"Too Many Requests",
				http.StatusTooManyRequests,
			)
			return
		}

		next.ServeHTTP(w, r)
	})
}
