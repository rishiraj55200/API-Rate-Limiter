package middleware

import (
	"log"
	"net/http"
	"strconv"
	"time"

	"rate-limiter/config"
	"rate-limiter/limiter"

	"github.com/gin-gonic/gin"
)

// RateLimiterMiddleware creates a gin middleware for rate limiting.
// It can scope limits based on User ID, API Key, or IP Address.
func RateLimiterMiddleware(rl limiter.RateLimiter, cfg *config.Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		// Priority: X-API-Key > X-User-ID > ClientIP
		key := c.GetHeader("X-API-Key")
		if key == "" {
			key = c.GetHeader("X-User-ID")
		}
		if key == "" {
			key = c.ClientIP()
		}

		// Optional: Support tier-based limits here if API key is provided
		// e.g., if key == "PREMIUM_KEY" -> bypass or different cfg
		// For simplicity, we just use the global config here, but it's easily extensible.

		res, err := rl.Allow(c.Request.Context(), key)
		if err != nil {
			log.Printf("Rate limiter error for key %s: %v\n", key, err)
			
			// Tradeoff: Fail-open vs Fail-closed.
			// Fail-open means if Redis is down, we still process the request to avoid completely breaking the API.
			// However, this risks overwhelming backend services under high load.
			// Fail-closed means we reject requests (500 or 429) if Redis is down, protecting the backend but causing a full outage.
			if cfg.FailOpen {
				log.Println("WARNING: Redis unreachable, failing open (allowing request)")
				c.Next()
				return
			}
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "Internal server error - rate limiter unavailable"})
			return
		}

		// Set headers
		c.Header("X-RateLimit-Limit", strconv.Itoa(res.Limit))
		c.Header("X-RateLimit-Remaining", strconv.Itoa(res.Remaining))
		c.Header("X-RateLimit-Reset", strconv.FormatInt(time.Now().Add(res.ResetIn).Unix(), 10))

		if !res.Allowed {
			c.Header("Retry-After", strconv.FormatInt(int64(res.ResetIn.Seconds()), 10))
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"error": "Too Many Requests",
			})
			return
		}

		c.Next()
	}
}
