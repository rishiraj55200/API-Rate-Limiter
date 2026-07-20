# Distributed API Rate Limiter (Go + Redis)

This project is a production-grade distributed API Rate Limiter built in Go. It uses Redis as a centralized state store, enabling it to operate correctly across multiple application instances (e.g., in a Kubernetes cluster or load-balanced environment).

## Core Features
- **Middleware Architecture:** Implemented as pluggable Gin middleware.
- **Multiple Algorithms:** 
  - `Fixed Window Counter`: Simplest algorithm, tracks requests in fixed time blocks.
  - `Sliding Window Counter`: Smooths out traffic spikes at window boundaries using a weighted average.
  - `Token Bucket`: Allows for bursts of traffic up to a capacity, refilling at a constant rate.
- **Atomic Operations:** Uses Redis Lua scripts (EVAL) to prevent race conditions.
- **Fail-Open Strategy:** Configurable behavior when Redis is down.

## Why Lua Scripts? (Atomic Check-and-Increment)
If we were to use standard Redis commands from Go (like `GET` followed by `INCR`), we would encounter race conditions. 
Imagine a limit of 10 requests:
1. Request A reads current count: 9.
2. Request B reads current count: 9.
3. Both requests see that the count is under the limit.
4. Both requests increment and are allowed through, exceeding the limit (total 11).

By moving the logic into a Lua script, Redis executes the entire script atomically as a single operation. No other Redis commands can run between the `GET` and `INCR` inside the script, guaranteeing strict adherence to the rate limit.

## Fail-Open vs Fail-Closed
When Redis becomes unreachable (e.g., network partition or Redis crash), the rate limiter middleware must decide how to handle incoming requests.
- **Fail-Open (Default here):** The middleware allows requests through, logging a warning. This prevents a Redis outage from causing a complete API outage, but risks overwhelming the backend services.
- **Fail-Closed:** The middleware returns a 500 or 429 error, protecting the backend but causing an API outage for clients.
This tradeoff is configurable via `cfg.FailOpen`.

## Running Locally

Requirements: Docker, Docker Compose

```bash
docker-compose up --build
```

## Example Usage

### 1. Public Route (No Rate Limit)
```bash
curl -i http://localhost:8080/api/public
```

### 2. Protected Route (Rate Limited)
```bash
curl -i -H "X-User-ID: user_123" http://localhost:8080/api/data
```
Notice the headers returned:
- `X-RateLimit-Limit`
- `X-RateLimit-Remaining`
- `X-RateLimit-Reset`

If you exceed the limit (10 req/min by default), you will receive a `429 Too Many Requests` with a `Retry-After` header.

## Load Testing
A basic load test script is included. To run it:
```bash
go run loadtest/main.go
```
This script will fire multiple concurrent requests to prove that the atomic Lua scripts correctly enforce the limits even under heavy concurrent load.
