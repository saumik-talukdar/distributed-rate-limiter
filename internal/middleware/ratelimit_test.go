package middleware

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/saumik-talukdar/distributed-rate-limiter/internal/limiter"
)

// mockLimiter provides controlled limiter decisions for middleware tests.
type mockLimiter struct {
	decision limiter.Decision
	err      error
	called   bool
	key      string
}

func (m *mockLimiter) Allow(
	_ context.Context,
	key string,
) (limiter.Decision, error) {
	m.called = true
	m.key = key

	return m.decision, m.err
}

func TestNewRateLimitMiddleware_InvalidDependencies(t *testing.T) {
	validLimiter := &mockLimiter{}
	validKeyFunc := func(*http.Request) (string, error) {
		return "client-1", nil
	}

	tests := []struct {
		name    string
		limiter Limiter
		keyFunc KeyFunc
		limit   int
	}{
		{
			name:    "nil limiter",
			limiter: nil,
			keyFunc: validKeyFunc,
			limit:   10,
		},
		{
			name:    "nil key function",
			limiter: validLimiter,
			keyFunc: nil,
			limit:   10,
		},
		{
			name:    "zero limit",
			limiter: validLimiter,
			keyFunc: validKeyFunc,
			limit:   0,
		},
		{
			name:    "negative limit",
			limiter: validLimiter,
			keyFunc: validKeyFunc,
			limit:   -1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewRateLimitMiddleware(
				tt.limiter,
				tt.keyFunc,
				tt.limit,
			)

			if err == nil {
				t.Fatal("expected constructor error")
			}
		})
	}
}

func TestRateLimitMiddleware_Handler_Allowed(t *testing.T) {
	mock := &mockLimiter{
		decision: limiter.Decision{
			Allowed:   true,
			Remaining: 9,
		},
	}

	keyFunc := func(*http.Request) (string, error) {
		return "user:1", nil
	}

	middleware, err := NewRateLimitMiddleware(mock, keyFunc, 10)
	if err != nil {
		t.Fatalf("failed to create middleware: %v", err)
	}

	nextCalled := false

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nextCalled = true
		w.WriteHeader(http.StatusOK)
	})

	handler := middleware.Handler(next)

	req := httptest.NewRequest(http.MethodGet, "/api/test", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d",
			http.StatusOK, rec.Code)
	}

	if !nextCalled {
		t.Error("next handler should have been called")
	}

	if !mock.called {
		t.Error("limiter should have been called")
	}

	if mock.key != "user:1" {
		t.Errorf("expected key user:1, got %s", mock.key)
	}

	if got := rec.Header().Get("X-RateLimit-Limit"); got != "10" {
		t.Errorf("expected limit 10, got %s", got)
	}

	if got := rec.Header().Get("X-RateLimit-Remaining"); got != "9" {
		t.Errorf("expected remaining 9, got %s", got)
	}
}

func TestRateLimitMiddleware_Handler_Rejected(t *testing.T) {
	mock := &mockLimiter{
		decision: limiter.Decision{
			Allowed:    false,
			Remaining:  0,
			RetryAfter: 2 * time.Second,
		},
	}

	keyFunc := func(*http.Request) (string, error) {
		return "user:1", nil
	}

	middleware, err := NewRateLimitMiddleware(mock, keyFunc, 10)
	if err != nil {
		t.Fatalf("failed to create middleware: %v", err)
	}

	nextCalled := false

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nextCalled = true
	})

	handler := middleware.Handler(next)

	req := httptest.NewRequest(http.MethodGet, "/api/test", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusTooManyRequests {
		t.Errorf(
			"expected status %d, got %d",
			http.StatusTooManyRequests,
			rec.Code,
		)
	}

	if nextCalled {
		t.Error("next handler should not have been called")
	}

	if got := rec.Header().Get("Retry-After"); got != "2" {
		t.Errorf("expected Retry-After 2, got %s", got)
	}

	if got := rec.Header().Get("X-RateLimit-Remaining"); got != "0" {
		t.Errorf("expected remaining 0, got %s", got)
	}
}

func TestRateLimitMiddleware_Handler_RetryAfterRounding(t *testing.T) {
	tests := []struct {
		name       string
		retryAfter time.Duration
		expected   string
	}{
		{
			name:       "fractional second",
			retryAfter: 500 * time.Millisecond,
			expected:   "1",
		},
		{
			name:       "one second",
			retryAfter: time.Second,
			expected:   "1",
		},
		{
			name:       "two and a half seconds",
			retryAfter: 2500 * time.Millisecond,
			expected:   "3",
		},
		{
			name:       "zero duration",
			retryAfter: 0,
			expected:   "1",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &mockLimiter{
				decision: limiter.Decision{
					Allowed:    false,
					RetryAfter: tt.retryAfter,
				},
			}

			middleware, err := NewRateLimitMiddleware(
				mock,
				func(*http.Request) (string, error) {
					return "user:1", nil
				},
				10,
			)
			if err != nil {
				t.Fatalf("failed to create middleware: %v", err)
			}

			handler := middleware.Handler(http.NotFoundHandler())

			req := httptest.NewRequest(http.MethodGet, "/", nil)
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			if got := rec.Header().Get("Retry-After"); got != tt.expected {
				t.Errorf("expected %s, got %s", tt.expected, got)
			}
		})
	}
}

func TestRateLimitMiddleware_Handler_LimiterError(t *testing.T) {
	mock := &mockLimiter{
		err: errors.New("storage unavailable"),
	}

	middleware, err := NewRateLimitMiddleware(
		mock,
		func(*http.Request) (string, error) {
			return "user:1", nil
		},
		10,
	)
	if err != nil {
		t.Fatalf("failed to create middleware: %v", err)
	}

	nextCalled := false

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nextCalled = true
	})

	handler := middleware.Handler(next)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf(
			"expected status %d, got %d",
			http.StatusServiceUnavailable,
			rec.Code,
		)
	}

	if nextCalled {
		t.Error("next handler should not be called on limiter failure")
	}
}

func TestRateLimitMiddleware_Handler_InvalidClientKey(t *testing.T) {
	tests := []struct {
		name string
		fn   KeyFunc
	}{
		{
			name: "key extraction error",
			fn: func(*http.Request) (string, error) {
				return "", ErrInvalidClientKey
			},
		},
		{
			name: "empty key",
			fn: func(*http.Request) (string, error) {
				return "", nil
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &mockLimiter{}

			middleware, err := NewRateLimitMiddleware(
				mock,
				tt.fn,
				10,
			)
			if err != nil {
				t.Fatalf("failed to create middleware: %v", err)
			}

			handler := middleware.Handler(http.NotFoundHandler())

			req := httptest.NewRequest(http.MethodGet, "/", nil)
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			if rec.Code != http.StatusBadRequest {
				t.Errorf("expected status %d, got %d",
					http.StatusBadRequest, rec.Code)
			}

			if mock.called {
				t.Error("limiter should not be called for invalid client key")
			}
		})
	}
}

func TestClientIP(t *testing.T) {
	tests := []struct {
		name       string
		remoteAddr string
		expected   string
		wantErr    bool
	}{
		{
			name:       "IPv4",
			remoteAddr: "192.168.1.10:54321",
			expected:   "192.168.1.10",
		},
		{
			name:       "IPv6",
			remoteAddr: "[2001:db8::1]:54321",
			expected:   "2001:db8::1",
		},
		{
			name:       "invalid address",
			remoteAddr: "invalid",
			wantErr:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.RemoteAddr = tt.remoteAddr

			got, err := ClientIP(req)

			if tt.wantErr {
				if err == nil {
					t.Fatal("expected an error")
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if got != tt.expected {
				t.Errorf("expected %s, got %s", tt.expected, got)
			}
		})
	}
}

// Ensure numeric formatting remains compatible with integer headers.
func TestRateLimitMiddleware_Handler_RemainingFormatting(t *testing.T) {
	mock := &mockLimiter{
		decision: limiter.Decision{
			Allowed:   true,
			Remaining: 2.5,
		},
	}

	middleware, err := NewRateLimitMiddleware(
		mock,
		func(*http.Request) (string, error) {
			return "user:1", nil
		},
		10,
	)
	if err != nil {
		t.Fatalf("failed to create middleware: %v", err)
	}

	handler := middleware.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	got := rec.Header().Get("X-RateLimit-Remaining")

	if _, err := strconv.ParseFloat(got, 64); err != nil {
		t.Fatalf("remaining header is not a valid number: %s", got)
	}

	if got != "2.5" {
		t.Errorf("expected 2.5, got %s", got)
	}
}
