package server

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/saumik-talukdar/distributed-rate-limiter/internal/middleware"
)

var ErrNilMiddleware = errors.New("rate limit middleware cannot be nil")

// Server represents the HTTP application.
type Server struct {
	mux        *http.ServeMux
	middleware *middleware.RateLimitMiddleware
}

// New creates a new HTTP server.
func New(rateLimiter *middleware.RateLimitMiddleware) (*Server, error) {
	if rateLimiter == nil {
		return nil, ErrNilMiddleware
	}

	s := &Server{
		mux:        http.NewServeMux(),
		middleware: rateLimiter,
	}

	s.registerRoutes()

	return s, nil
}

// registerRoutes registers application endpoints.
func (s *Server) registerRoutes() {
	s.mux.HandleFunc("GET /healthz", s.healthCheck)

	testHandler := http.HandlerFunc(s.testHandler)

	s.mux.Handle(
		"GET /api/test",
		s.middleware.Handler(testHandler),
	)
}

// healthCheck reports application health.
func (s *Server) healthCheck(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	_ = json.NewEncoder(w).Encode(map[string]string{
		"status": "ok",
	})
}

// testHandler is a sample protected endpoint.
func (s *Server) testHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	_ = json.NewEncoder(w).Encode(map[string]string{
		"message": "Request allowed",
	})
}

// Handler returns the HTTP handler.
func (s *Server) Handler() http.Handler {
	return s.mux
}
