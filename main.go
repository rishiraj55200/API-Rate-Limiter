package main

import (
	"context"
	"log"
	"os"

	"rate-limiter/config"
	"rate-limiter/handlers"
	"rate-limiter/limiter"
	"rate-limiter/middleware"

	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"
)

func main() {
	cfg := config.DefaultConfig()

	// Override with environment variables if present
	if redisAddr := os.Getenv("REDIS_ADDR"); redisAddr != "" {
		cfg.RedisAddr = redisAddr
	}
	if algo := os.Getenv("RATE_LIMIT_ALGO"); algo != "" {
		cfg.Algorithm = config.Algorithm(algo)
	}

	log.Printf("Starting application with algorithm: %s, Limit: %d", cfg.Algorithm, cfg.Limit)

	rdb := redis.NewClient(&redis.Options{
		Addr:     cfg.RedisAddr,
		Password: cfg.RedisPass,
		DB:       cfg.RedisDB,
	})

	// Test Redis connection
	if err := rdb.Ping(context.Background()).Err(); err != nil {
		log.Printf("Warning: Failed to connect to Redis at %s: %v", cfg.RedisAddr, err)
	} else {
		log.Printf("Connected to Redis at %s", cfg.RedisAddr)
	}

	rl := limiter.NewRedisRateLimiter(rdb, cfg)
	rateLimitMiddleware := middleware.RateLimiterMiddleware(rl, cfg)

	router := gin.Default()

	// Unprotected routes
	router.GET("/api/public", handlers.PublicData)
	router.GET("/metrics", handlers.Metrics)

	// Protected routes group
	protected := router.Group("/api")
	protected.Use(rateLimitMiddleware)
	{
		protected.GET("/data", handlers.ProtectedData)
		protected.POST("/upload", handlers.ProtectedUpload)
	}

	log.Printf("Server listening on %s", cfg.ServerPort)
	if err := router.Run(cfg.ServerPort); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}
