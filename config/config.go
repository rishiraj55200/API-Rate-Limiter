package config

import (
	"time"
)

type Algorithm string

const (
	FixedWindow   Algorithm = "fixed_window"
	SlidingWindow Algorithm = "sliding_window"
	TokenBucket   Algorithm = "token_bucket"
)

type Config struct {
	RedisAddr  string
	RedisPass  string
	RedisDB    int
	ServerPort string

	// Rate limiter settings
	Algorithm Algorithm
	Limit     int           // Max requests
	Window    time.Duration // Time window (e.g., 1 * time.Minute)

	// For token bucket specifically
	RefillRate int // tokens per second

	// Fail-open strategy: if Redis is down, should we allow the request?
	FailOpen bool
}

func DefaultConfig() *Config {
	return &Config{
		RedisAddr:  "localhost:6379",
		RedisPass:  "",
		RedisDB:    0,
		ServerPort: ":8080",
		Algorithm:  FixedWindow,
		Limit:      10, // 10 requests
		Window:     time.Minute,
		RefillRate: 1, // 1 req/sec refill
		FailOpen:   true,
	}
}
