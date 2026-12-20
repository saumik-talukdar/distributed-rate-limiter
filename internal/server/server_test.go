package server

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/saumik-talukdar/distributed-rate-limiter/internal/limiter"
	"github.com/saumik-talukdar/distributed-rate-limiter/internal/middleware"
)

type mockLimiter struct {
	decision limiter.Decision
	err      error
	called   bool
}

func (m *mockLimiter) Allow(
	_ context.Context,
	_ string,
) (limiter.Decision, error) {
	m.called = true
	return m.decision, m.err
}

func newTestServer(t *testing.T, mock *mockLimiter) *Server {
	t.Helper()

	rateLimitMiddleware, err := middleware.NewRateLimitMiddleware(
		mock,
		func(*http.Request) (string, error) {
			return "test-client", nil
		},
		10,
	)
	if err != nil {
		t.Fatalf("failed to create middleware: %v", err)
	}

	s, err := New(rateLimitMiddleware)
	if err != nil {
		t.Fatalf("failed to create server: %v", err)
	}

	return s
}

func TestNew_NilMiddleware(t *testing.T) {
	s, err := New(nil)

	if !errors.Is(err, ErrNilMiddleware) {
		t.Fatalf("expected ErrNilMiddleware, got %v", err)
	}

	if s != nil {
		t.Fatal("expected nil server")
	}
}

func TestServer_HealthCheck(t *testing.T) {
	mock := &mockLimiter{
		decision: limiter.Decision{Allowed: true},
	}

	s := newTestServer(t, mock)

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()

	s.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d",
			http.StatusOK, rec.Code)
	}

	if mock.called {
		t.Fatal("health check should not invoke rate limiter")
	}
}

func TestServer_TestEndpoint_Allowed(t *testing.T) {
	mock := &mockLimiter{
		decision: limiter.Decision{
			Allowed:   true,
			Remaining: 9,
		},
	}

	s := newTestServer(t, mock)

	req := httptest.NewRequest(http.MethodGet, "/api/test", nil)
	rec := httptest.NewRecorder()

	s.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d",
			http.StatusOK, rec.Code)
	}

	if !mock.called {
		t.Fatal("expected rate limiter to be called")
	}
}

func TestServer_TestEndpoint_Rejected(t *testing.T) {
	mock := &mockLimiter{
		decision: limiter.Decision{
			Allowed:   false,
			Remaining: 0,
		},
	}

	s := newTestServer(t, mock)

	req := httptest.NewRequest(http.MethodGet, "/api/test", nil)
	rec := httptest.NewRecorder()

	s.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected status %d, got %d",
			http.StatusTooManyRequests, rec.Code)
	}
}
