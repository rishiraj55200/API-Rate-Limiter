package limiter

import (
	"context"
	"fmt"
	"time"

	"rate-limiter/config"

	"github.com/go-redis/redis/v8"
)

type RateLimitResult struct {
	Allowed   bool
	Remaining int
	Limit     int
	ResetIn   time.Duration
}

type RateLimiter interface {
	Allow(ctx context.Context, key string) (*RateLimitResult, error)
}

type redisRateLimiter struct {
	client *redis.Client
	cfg    *config.Config
}

func NewRedisRateLimiter(client *redis.Client, cfg *config.Config) RateLimiter {
	return &redisRateLimiter{
		client: client,
		cfg:    cfg,
	}
}

func (r *redisRateLimiter) Allow(ctx context.Context, key string) (*RateLimitResult, error) {
	switch r.cfg.Algorithm {
	case config.FixedWindow:
		return r.fixedWindow(ctx, key)
	case config.SlidingWindow:
		return r.slidingWindow(ctx, key)
	case config.TokenBucket:
		return r.tokenBucket(ctx, key)
	default:
		return nil, fmt.Errorf("unknown algorithm: %v", r.cfg.Algorithm)
	}
}

func (r *redisRateLimiter) fixedWindow(ctx context.Context, key string) (*RateLimitResult, error) {
	now := time.Now().Unix()
	windowSecs := int64(r.cfg.Window.Seconds())
	currentWindow := now / windowSecs
	redisKey := fmt.Sprintf("rate:%s:%d", key, currentWindow)

	res, err := r.client.Eval(ctx, fixedWindowScript, []string{redisKey}, r.cfg.Limit, windowSecs).Result()
	if err != nil {
		return nil, err
	}

	return r.parseResult(res, r.cfg.Limit, r.cfg.Window)
}

func (r *redisRateLimiter) slidingWindow(ctx context.Context, key string) (*RateLimitResult, error) {
	now := time.Now()
	windowSecs := int64(r.cfg.Window.Seconds())
	currentWindow := now.Unix() / windowSecs
	prevWindow := currentWindow - 1

	currentKey := fmt.Sprintf("rate:slide:%s:%d", key, currentWindow)
	prevKey := fmt.Sprintf("rate:slide:%s:%d", key, prevWindow)

	// Fraction of current window elapsed (0 to 1) -> sent as per thousand
	elapsedFractionThousand := int64(float64(now.Unix()%windowSecs) / float64(windowSecs) * 1000)

	res, err := r.client.Eval(ctx, slidingWindowScript, []string{currentKey, prevKey}, r.cfg.Limit, windowSecs, elapsedFractionThousand).Result()
	if err != nil {
		return nil, err
	}

	return r.parseResult(res, r.cfg.Limit, r.cfg.Window)
}

func (r *redisRateLimiter) tokenBucket(ctx context.Context, key string) (*RateLimitResult, error) {
	redisKey := fmt.Sprintf("rate:token:%s", key)
	now := time.Now().Unix()

	res, err := r.client.Eval(ctx, tokenBucketScript, []string{redisKey}, r.cfg.Limit, r.cfg.RefillRate, now, 1).Result()
	if err != nil {
		return nil, err
	}

	return r.parseResult(res, r.cfg.Limit, time.Second) // Assuming reset in 1s for token refill
}

func (r *redisRateLimiter) parseResult(res interface{}, limit int, resetIn time.Duration) (*RateLimitResult, error) {
	arr, ok := res.([]interface{})
	if !ok || len(arr) != 2 {
		return nil, fmt.Errorf("unexpected lua result: %v", res)
	}

	allowedInt, ok1 := arr[0].(int64)
	remainingInt, ok2 := arr[1].(int64)

	if !ok1 || !ok2 {
		return nil, fmt.Errorf("unexpected lua result types: %v", res)
	}

	return &RateLimitResult{
		Allowed:   allowedInt == 1,
		Remaining: int(remainingInt),
		Limit:     limit,
		ResetIn:   resetIn,
	}, nil
}
