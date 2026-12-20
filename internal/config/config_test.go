package config

import (
	"math"
	"os"
	"testing"
	"time"
)

func TestLoad_DefaultValues(t *testing.T) {
	clearConfigEnv(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}

	if cfg.Host != "127.0.0.1" {
		t.Errorf("unexpected host: %s", cfg.Host)
	}

	if cfg.Port != 8080 {
		t.Errorf("unexpected port: %d", cfg.Port)
	}

	if cfg.RateLimitCapacity != 10 {
		t.Errorf("unexpected capacity: %f", cfg.RateLimitCapacity)
	}

	if cfg.RateLimitRefillRate != 1 {
		t.Errorf("unexpected refill rate: %f", cfg.RateLimitRefillRate)
	}

	if cfg.ReadTimeout != 5*time.Second {
		t.Errorf("unexpected read timeout: %s", cfg.ReadTimeout)
	}

	if cfg.WriteTimeout != 10*time.Second {
		t.Errorf("unexpected write timeout: %s", cfg.WriteTimeout)
	}

	if cfg.IdleTimeout != 60*time.Second {
		t.Errorf("unexpected idle timeout: %s", cfg.IdleTimeout)
	}

	if cfg.ShutdownTimeout != 10*time.Second {
		t.Errorf("unexpected shutdown timeout: %s", cfg.ShutdownTimeout)
	}

	if cfg.Address() != "127.0.0.1:8080" {
		t.Errorf("unexpected address: %s", cfg.Address())
	}
}

func clearConfigEnv(t *testing.T) {
	t.Helper()

	keys := []string{
		"SERVER_HOST",
		"SERVER_PORT",
		"RATE_LIMIT_CAPACITY",
		"RATE_LIMIT_REFILL_RATE",
		"SERVER_READ_TIMEOUT",
		"SERVER_WRITE_TIMEOUT",
		"SERVER_IDLE_TIMEOUT",
		"SERVER_SHUTDOWN_TIMEOUT",
	}

	for _, key := range keys {
		value, exists := os.LookupEnv(key)

		if err := os.Unsetenv(key); err != nil {
			t.Fatalf("failed to unset %s: %v", key, err)
		}

		t.Cleanup(func() {
			if exists {
				if err := os.Setenv(key, value); err != nil {
					t.Errorf("failed to restore %s: %v", key, err)
				}
			} else {
				if err := os.Unsetenv(key); err != nil {
					t.Errorf("failed to restore %s: %v", key, err)
				}
			}
		})
	}
}

func TestLoad_InvalidEnvironmentValues(t *testing.T) {
	tests := []struct {
		name  string
		key   string
		value string
	}{
		{"invalid port", "SERVER_PORT", "abc"},
		{"invalid capacity", "RATE_LIMIT_CAPACITY", "abc"},
		{"invalid refill rate", "RATE_LIMIT_REFILL_RATE", "abc"},
		{"invalid read timeout", "SERVER_READ_TIMEOUT", "abc"},
		{"invalid write timeout", "SERVER_WRITE_TIMEOUT", "abc"},
		{"invalid idle timeout", "SERVER_IDLE_TIMEOUT", "abc"},
		{"invalid shutdown timeout", "SERVER_SHUTDOWN_TIMEOUT", "abc"},
		{"empty host", "SERVER_HOST", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(tt.key, tt.value)

			_, err := Load()
			if err == nil {
				t.Fatal("expected configuration error")
			}
		})
	}
}

func TestConfig_Validate_InvalidValues(t *testing.T) {
	cfg := Config{
		Host:                "127.0.0.1",
		Port:                8080,
		RateLimitCapacity:   10,
		RateLimitRefillRate: 1,
		ReadTimeout:         time.Second,
		WriteTimeout:        time.Second,
		IdleTimeout:         time.Second,
		ShutdownTimeout:     time.Second,
	}

	tests := []struct {
		name   string
		mutate func(*Config)
	}{
		{"invalid port", func(c *Config) { c.Port = 70000 }},
		{"zero capacity", func(c *Config) { c.RateLimitCapacity = 0 }},
		{"NaN capacity", func(c *Config) { c.RateLimitCapacity = math.NaN() }},
		{"infinite capacity", func(c *Config) { c.RateLimitCapacity = math.Inf(1) }},
		{"zero refill rate", func(c *Config) { c.RateLimitRefillRate = 0 }},
		{"negative read timeout", func(c *Config) { c.ReadTimeout = -time.Second }},
		{"zero write timeout", func(c *Config) { c.WriteTimeout = 0 }},
		{"zero idle timeout", func(c *Config) { c.IdleTimeout = 0 }},
		{"zero shutdown timeout", func(c *Config) { c.ShutdownTimeout = 0 }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testConfig := cfg
			tt.mutate(&testConfig)

			if err := testConfig.Validate(); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}
