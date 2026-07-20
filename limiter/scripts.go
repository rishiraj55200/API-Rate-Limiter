package limiter

// Lua scripts for atomic operations in Redis.
// We use Lua scripts (EVAL) to ensure that reading the current count and updating it
// happens as a single, indivisible operation in Redis. If we did a GET followed by a SET/INCR
// in Go, two concurrent requests could both read the same GET value and incorrectly both be allowed.
// Redis executes Lua scripts atomically, solving the race condition.

const fixedWindowScript = `
local key = KEYS[1]
local limit = tonumber(ARGV[1])
local window = tonumber(ARGV[2])

local current = tonumber(redis.call("get", key) or "0")
if current >= limit then
    return {0, limit - current}
else
    redis.call("incr", key)
    if current == 0 then
        redis.call("expire", key, window)
    end
    return {1, limit - current - 1}
end
`

const slidingWindowScript = `
local current_key = KEYS[1]
local prev_key = KEYS[2]
local limit = tonumber(ARGV[1])
local window_size = tonumber(ARGV[2])
local elapsed_fraction = tonumber(ARGV[3]) / 1000.0 -- Passed in as per thousand for floating point math

local prev_count = tonumber(redis.call("get", prev_key) or "0")
local current_count = tonumber(redis.call("get", current_key) or "0")

-- Calculate weighted average
local estimated_count = (prev_count * (1 - elapsed_fraction)) + current_count + 1

if estimated_count > limit then
    return {0, math.max(0, math.floor(limit - estimated_count + 1))}
else
    redis.call("incr", current_key)
    if current_count == 0 then
        redis.call("expire", current_key, window_size * 2)
    end
    return {1, math.max(0, math.floor(limit - estimated_count))}
end
`

const tokenBucketScript = `
local tokens_key = KEYS[1]
local timestamp_key = KEYS[1] .. ":ts"
local capacity = tonumber(ARGV[1])
local refill_rate = tonumber(ARGV[2])
local now = tonumber(ARGV[3])
local requested = tonumber(ARGV[4])

local last_tokens = tonumber(redis.call("get", tokens_key))
if last_tokens == nil then
    last_tokens = capacity
end
local last_refreshed = tonumber(redis.call("get", timestamp_key))
if last_refreshed == nil then
    last_refreshed = now
end

local delta = math.max(0, now - last_refreshed)
local filled_tokens = math.min(capacity, last_tokens + (delta * refill_rate))
local allowed = filled_tokens >= requested

local new_tokens = filled_tokens
if allowed then
    new_tokens = filled_tokens - requested
end

-- Set keys with expiration to avoid memory leaks for inactive users
-- Expiry is time to completely fill bucket
local ttl = math.ceil(capacity / refill_rate)

redis.call("setex", tokens_key, ttl, new_tokens)
redis.call("setex", timestamp_key, ttl, now)

if allowed then
    return {1, new_tokens}
else
    return {0, new_tokens}
end
`
