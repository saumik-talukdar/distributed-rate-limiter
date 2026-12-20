package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/saumik-talukdar/distributed-rate-limiter/internal/config"
	"github.com/saumik-talukdar/distributed-rate-limiter/internal/limiter"
	"github.com/saumik-talukdar/distributed-rate-limiter/internal/middleware"
	"github.com/saumik-talukdar/distributed-rate-limiter/internal/server"
	"github.com/saumik-talukdar/distributed-rate-limiter/internal/storage"
)

func main() {
	if err := run(); err != nil {
		log.Printf("application error: %v", err)
		os.Exit(1)
	}
}

func run() error {
	// Load and validate application configuration.
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	// Construct storage.
	store := storage.NewMemoryStore()

	// Construct the token bucket limiter.
	tokenBucket, err := limiter.NewTokenBucket(
		store,
		limiter.Config{
			Capacity:   cfg.RateLimitCapacity,
			RefillRate: cfg.RateLimitRefillRate,
		},
		limiter.SystemClock{},
	)
	if err != nil {
		return err
	}

	// Construct HTTP rate-limit middleware.
	rateLimitMiddleware, err := middleware.NewRateLimitMiddleware(
		tokenBucket,
		middleware.ClientIP,
		int(cfg.RateLimitCapacity),
	)
	if err != nil {
		return err
	}

	// Construct the HTTP application.
	app, err := server.New(rateLimitMiddleware)
	if err != nil {
		return err
	}

	// Configure the HTTP server.
	httpServer := &http.Server{
		Addr:         cfg.Address(),
		Handler:      app.Handler(),
		ReadTimeout:  cfg.ReadTimeout,
		WriteTimeout: cfg.WriteTimeout,
		IdleTimeout:  cfg.IdleTimeout,
	}

	// Listen for termination signals.
	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	serverErrors := make(chan error, 1)

	go func() {
		log.Printf("HTTP server listening on %s", cfg.Address())

		if err := httpServer.ListenAndServe(); err != nil &&
			!errors.Is(err, http.ErrServerClosed) {
			serverErrors <- err
		}

		close(serverErrors)
	}()

	// Wait for either a termination signal or server failure.
	select {
	case <-ctx.Done():
		log.Println("shutdown signal received")

	case err := <-serverErrors:
		if err != nil {
			return err
		}
	}

	// Gracefully shut down the HTTP server.
	shutdownCtx, cancel := context.WithTimeout(
		context.Background(),
		cfg.ShutdownTimeout,
	)
	defer cancel()

	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		log.Printf("graceful shutdown failed: %v", err)

		if closeErr := httpServer.Close(); closeErr != nil {
			return closeErr
		}

		return err
	}

	log.Println("HTTP server stopped gracefully")

	return nil
}
