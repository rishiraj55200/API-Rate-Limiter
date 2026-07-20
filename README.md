# RateGuard ⚡

## 1. Project Overview

### 1.1 Product Summary

**RateGuard** is a distributed API rate limiter built in Go, designed to run correctly across multiple horizontally-scaled instances of an API — not just a single process. It supports:

- **Three interchangeable algorithms** — Fixed Window, Sliding Window Counter, and Token Bucket
- **Atomic Redis-backed enforcement** — no race conditions under concurrent load, even across instances
- **Flexible client scoping** — per-user, per-API-key, or per-IP limiting
- **Configurable failure mode** — fail-open or fail-closed when Redis is unreachable
- **Standard rate-limit headers** — `X-RateLimit-*` and `Retry-After`, matching conventions used by Stripe/GitHub APIs

### 1.2 Architecture Principle

The rate limiter is implemented as **pluggable middleware** sitting in front of any route group — it owns no business logic, only a decision: allow or reject. All shared state (counts, tokens, timestamps) lives in **Redis**, so any number of API instances behind a load balancer enforce the same limit against the same client, instead of each instance keeping its own (incorrect) count.

| Component | Owns | Talks To |
|---|---|---|
| **Middleware** | Key extraction, header injection, 429 responses | Limiter interface |
| **Limiter** | Algorithm dispatch (fixed/sliding/token) | Redis (via Lua scripts) |
| **Redis** | Counts, tokens, timestamps — single source of truth | — |

---

## 2. Tech Stack

![Go](https://img.shields.io/badge/Go%201.21+-00ADD8?style=for-the-badge&logo=go&logoColor=white)
![Gin](https://img.shields.io/badge/Gin-008ECF?style=for-the-badge&logo=gin&logoColor=white)
![Redis](https://img.shields.io/badge/Redis-DC382D?style=for-the-badge&logo=redis&logoColor=white)
![Docker](https://img.shields.io/badge/Docker%20Compose-2496ED?style=for-the-badge&logo=docker&logoColor=white)
![Lua](https://img.shields.io/badge/Lua%20Scripts-2C2D72?style=for-the-badge&logo=lua&logoColor=white)

| Concern | Choice |
|---|---|
| Language | Go |
| Web framework | Gin |
| Shared state | Redis (single instance in this project; Cluster-ready design) |
| Atomicity | Redis Lua scripts (`EVAL`) |
| Containerization | Docker + docker-compose |
| Load testing | Custom Go concurrent client (`loadtest/main.go`) |
| Entry point | `main.go` |

---

## 3. High-Level System Architecture

```mermaid
graph TB
    subgraph Client["🖥️ Client"]
        C["API Consumer<br/>sends X-API-Key / X-User-ID"]
    end

    subgraph App["⚙️ Go Application"]
        MW["Rate Limiter Middleware<br/>key extraction + headers"]
        LIM["Limiter<br/>algorithm dispatch"]
        H["Route Handlers<br/>/api/data, /api/upload"]
    end

    subgraph Data["💾 Data"]
        R[("Redis<br/>counts / tokens / timestamps")]
    end

    C -- "1. HTTP request" --> MW
    MW -- "2. Allow(key)" --> LIM
    LIM -- "3. EVAL Lua script" --> R
    R -- "4. allowed / remaining" --> LIM
    LIM -- "5. result" --> MW
    MW -- "6a. allowed" --> H
    MW -- "6b. rejected" --> C

    style Client fill:#3b1f1f,stroke:#e05555
    style App fill:#1f3b26,stroke:#4ad978
    style Data fill:#3b331f,stroke:#d9a84a
```

**Legend:** 🔴 Client · 🟢 Application · 🟡 Data layer

---

## 4. Request Flow (Sequence)

```mermaid
sequenceDiagram
    participant C as Client
    participant MW as Middleware
    participant L as Limiter
    participant R as Redis

    C->>MW: GET /api/data (X-User-ID: user_123)
    MW->>MW: Extract key (API key → user ID → IP)
    MW->>L: Allow(ctx, key)
    L->>R: EVAL <algorithm-script> KEYS[...] ARGV[limit, window]
    R->>R: Atomically read count/tokens, compare, increment
    R-->>L: {allowed, remaining}
    L-->>MW: RateLimitResult

    alt allowed
        MW->>MW: Set X-RateLimit-* headers
        MW-->>C: 200 OK + data
    else limit exceeded
        MW->>MW: Set Retry-After header
        MW-->>C: 429 Too Many Requests
    end
```

---

## 5. Algorithms

Selectable via `config.Algorithm` (`fixed_window`, `sliding_window`, `token_bucket`) — swap with zero code changes, just an env var.

| Algorithm | Mechanism | Tradeoff |
|---|---|---|
| **Fixed Window** | Counts requests in a fixed time bucket (`rate:<key>:<window_number>`) | Simple, cheap — but allows a 2x burst at window boundaries |
| **Sliding Window Counter** | Weighted average of current + previous window, weighted by elapsed fraction of current window | Smooths boundary bursts without storing every timestamp |
| **Token Bucket** | Bucket of tokens refilling at a fixed rate up to a capacity; each request consumes one | Allows legitimate bursts while enforcing a long-term average — same approach used by Stripe and AWS API Gateway |

**Notes on implementation:**
- All three run as **Redis Lua scripts** (`limiter/scripts.go`) so the check-and-update sequence is atomic — no read/write race between concurrent requests.
- Fixed and sliding window keys are automatically expired (`EXPIRE`) so Redis memory doesn't grow unbounded for inactive clients.
- Token bucket stores both `tokens` and `last_refreshed_at` per key, with a TTL equal to the time it would take to fully refill — inactive buckets clean themselves up.

---

## 6. Project Structure

```
rate-limiter/
├── main.go                     # wiring: config, Redis client, router, routes
├── config/
│   └── config.go                # Algorithm, Limit, Window, RefillRate, FailOpen
├── limiter/
│   ├── limiter.go               # RateLimiter interface + algorithm dispatch
│   └── scripts.go               # the three Lua scripts
├── middleware/
│   └── rate_limiter.go           # Gin middleware: key extraction, headers, 429s
├── handlers/
│   └── handlers.go               # public/protected/metrics routes
├── loadtest/
│   └── main.go                   # concurrent load test client
├── docker-compose.yml            # app + Redis, one command to run both
└── Dockerfile
```

---

## 7. API Reference

### Routes

| Method | Endpoint | Description | Rate Limited |
|---|---|---|---|
| GET | `/api/public` | Sample unprotected route | ❌ |
| GET | `/api/data` | Sample protected route | ✅ |
| POST | `/api/upload` | Sample protected route (dummy upload) | ✅ |
| GET | `/metrics` | Placeholder for accept/reject stats | ❌ |

### Rate-limit scoping (request headers)

| Header | Purpose | Priority |
|---|---|---|
| `X-API-Key` | Scope limit to an API key/tier | 1st |
| `X-User-ID` | Scope limit to a logged-in user | 2nd |
| *(none — falls back to)* client IP | Anonymous traffic | 3rd |

### Response headers

| Header | Meaning |
|---|---|
| `X-RateLimit-Limit` | Max requests allowed in the current window/bucket |
| `X-RateLimit-Remaining` | Requests left before the client is rate limited |
| `X-RateLimit-Reset` | Unix timestamp when the window/bucket resets |
| `Retry-After` | *(429 only)* Seconds to wait before retrying |

---

## 8. Getting Started

### Prerequisites
- Docker & Docker Compose
- Go 1.21+ (only needed for running the load test locally, outside Docker)

### Step 1 — Start the stack
```bash
docker-compose up --build
```
Spins up **Redis** (`:6379`) and the **Go app** (`:8080`) together.

### Step 2 — Configure (optional overrides via env vars)
```env
REDIS_ADDR=redis:6379
RATE_LIMIT_ALGO=fixed_window   # fixed_window | sliding_window | token_bucket
```

### Step 3 — Try it
```bash
# Unprotected route
curl -i http://localhost:8080/api/public

# Protected route, scoped to a user
curl -i -H "X-User-ID: user_123" http://localhost:8080/api/data

# Switch algorithm without touching code
RATE_LIMIT_ALGO=token_bucket docker-compose up --build
```

### Step 4 — Load test
```bash
go run loadtest/main.go
```
Fires concurrent requests to prove the atomic Lua scripts enforce the limit correctly even under heavy concurrent load — the practical proof that the race condition described below is actually prevented.

---

## 9. Key Engineering Highlights

- **Atomicity via Redis Lua scripts** — check-and-increment happens as one indivisible operation; without this, two concurrent requests could both read the same under-limit count and both be incorrectly allowed through, exceeding the configured limit.
- **Config-driven algorithm selection** — the same middleware serves any of three algorithms based on a single config field, no route-level code duplication.
- **Priority-based key scoping** — `X-API-Key → X-User-ID → IP`, so anonymous and authenticated traffic are limited independently and sensibly.
- **Fail-open resilience by default** — if Redis is unreachable, the middleware allows requests through with a logged warning rather than taking the whole API down; configurable to fail-closed if protecting the backend matters more than availability.
- **Self-expiring Redis keys** — every algorithm sets a TTL on its keys, so inactive clients don't leave stale counters accumulating in Redis forever.
- **Standard-compliant response headers** — `X-RateLimit-*` and `Retry-After` follow the same conventions as production APIs (Stripe, GitHub), so any client library that already understands rate-limit headers works against this out of the box.

---

## 10. Known Limitations / Possible Improvements

- Token bucket's stored token count can be fractional, but the Go-side result parser currently expects an integer — worth hardening with explicit float handling.
- Tier-based limits (free vs paid API keys) are stubbed in the middleware but not yet wired to a per-key config lookup.
- `/metrics` currently returns a placeholder — a real implementation would aggregate counts from Redis or export to Prometheus.
- Redis is a single point of failure in this setup — a production deployment would run Redis Cluster or Sentinel for high availability.
