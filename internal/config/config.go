package config

import (
	"fmt"
	"math"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config contains application configuration.
type Config struct {
	Host                string
	Port                int
	RateLimitCapacity   float64
	RateLimitRefillRate float64

	ReadTimeout     time.Duration
	WriteTimeout    time.Duration
	IdleTimeout     time.Duration
	ShutdownTimeout time.Duration
}

// Address returns the server's network address.
func (c Config) Address() string {
	return net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
}

// Load reads configuration from environment variables.
func Load() (Config, error) {
	cfg := Config{
		Host:                "127.0.0.1",
		Port:                8080,
		RateLimitCapacity:   10,
		RateLimitRefillRate: 1,
		ReadTimeout:         5 * time.Second,
		WriteTimeout:        10 * time.Second,
		IdleTimeout:         60 * time.Second,
		ShutdownTimeout:     10 * time.Second,
	}

	var err error

	if value, ok := os.LookupEnv("SERVER_HOST"); ok {
		cfg.Host = strings.TrimSpace(value)
	}

	if cfg.Port, err = intEnv("SERVER_PORT", cfg.Port); err != nil {
		return Config{}, err
	}

	if cfg.RateLimitCapacity, err = floatEnv(
		"RATE_LIMIT_CAPACITY",
		cfg.RateLimitCapacity,
	); err != nil {
		return Config{}, err
	}

	if cfg.RateLimitRefillRate, err = floatEnv(
		"RATE_LIMIT_REFILL_RATE",
		cfg.RateLimitRefillRate,
	); err != nil {
		return Config{}, err
	}

	if cfg.ReadTimeout, err = durationEnv(
		"SERVER_READ_TIMEOUT",
		cfg.ReadTimeout,
	); err != nil {
		return Config{}, err
	}

	if cfg.WriteTimeout, err = durationEnv(
		"SERVER_WRITE_TIMEOUT",
		cfg.WriteTimeout,
	); err != nil {
		return Config{}, err
	}

	if cfg.IdleTimeout, err = durationEnv(
		"SERVER_IDLE_TIMEOUT",
		cfg.IdleTimeout,
	); err != nil {
		return Config{}, err
	}

	if cfg.ShutdownTimeout, err = durationEnv(
		"SERVER_SHUTDOWN_TIMEOUT",
		cfg.ShutdownTimeout,
	); err != nil {
		return Config{}, err
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

// Validate checks whether the configuration is valid.
func (c Config) Validate() error {
	if c.Host == "" {
		return fmt.Errorf("SERVER_HOST cannot be empty")
	}

	if c.Port < 1 || c.Port > 65535 {
		return fmt.Errorf("SERVER_PORT must be between 1 and 65535")
	}

	if c.RateLimitCapacity <= 0 ||
		math.IsNaN(c.RateLimitCapacity) ||
		math.IsInf(c.RateLimitCapacity, 0) {
		return fmt.Errorf("RATE_LIMIT_CAPACITY must be a finite positive number")
	}

	if c.RateLimitRefillRate <= 0 ||
		math.IsNaN(c.RateLimitRefillRate) ||
		math.IsInf(c.RateLimitRefillRate, 0) {
		return fmt.Errorf("RATE_LIMIT_REFILL_RATE must be a finite positive number")
	}

	if c.ReadTimeout <= 0 {
		return fmt.Errorf("SERVER_READ_TIMEOUT must be positive")
	}

	if c.WriteTimeout <= 0 {
		return fmt.Errorf("SERVER_WRITE_TIMEOUT must be positive")
	}

	if c.IdleTimeout <= 0 {
		return fmt.Errorf("SERVER_IDLE_TIMEOUT must be positive")
	}

	if c.ShutdownTimeout <= 0 {
		return fmt.Errorf("SERVER_SHUTDOWN_TIMEOUT must be positive")
	}

	return nil
}

func intEnv(name string, fallback int) (int, error) {
	value, ok := os.LookupEnv(name)
	if !ok {
		return fallback, nil
	}

	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("%s: invalid integer: %w", name, err)
	}

	return parsed, nil
}

func floatEnv(name string, fallback float64) (float64, error) {
	value, ok := os.LookupEnv(name)
	if !ok {
		return fallback, nil
	}

	parsed, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return 0, fmt.Errorf("%s: invalid number: %w", name, err)
	}

	return parsed, nil
}

func durationEnv(name string, fallback time.Duration) (time.Duration, error) {
	value, ok := os.LookupEnv(name)
	if !ok {
		return fallback, nil
	}

	parsed, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("%s: invalid duration: %w", name, err)
	}

	return parsed, nil
}
