# Go Rate Limiter

A small, dependency-free Go library for concurrency-safe, in-memory rate limiting.
Five algorithms share one admission-control interface, automatic idle-state cleanup,
and standard `net/http` middleware.

**v0.1.0 is prepared locally and has not been published yet.** Go 1.22 or newer is
required. State belongs to one process; replicas do not share quotas.

## Install

After the maintainer publishes the v0.1.0 tag:

```sh
go get github.com/surajkumarsikhar/rate-limiter@v0.1.0
```

For local development before publication, clone this repository and run `go test ./...`.
The import name is `ratelimiter` even though the repository name contains a hyphen.

## Choose an algorithm

Let K be the number of retained keys and L the request limit.

| Algorithm | Behavior | Allow time | Retained state |
| --- | --- | --- | --- |
| Fixed Window | Quota per aligned window; bursts can straddle boundaries | O(1) expected | O(K) |
| Token Bucket | Initial burst up to capacity; continuous fractional refill | O(1) expected | O(K) |
| Sliding Window Log | Exact accepted-request quota in `(now-window, now]` | O(1) amortized; O(L) for expiration/growth | O(KL) worst case |
| Sliding Window Counter | Weighted estimate from current and previous windows | O(1) expected | O(K) |
| Leaky Bucket | Burst up to capacity; continuously draining accepted load | O(1) expected | O(K) |

Map operations are expected O(1). Mutex wait time is additional. Cleanup scans
O(K) states, or up to O(KL) timestamps for the log, while holding the limiter mutex.
The counter can admit more or fewer requests than an exact rolling window because
it assumes usage was spread uniformly through the previous window.

Leaky Bucket here is a **non-blocking policer**: it accepts or rejects immediately.
It does not queue, delay, or execute requests at a fixed cadence. With matching
capacity and rates its ideal admission behavior is equivalent to Token Bucket,
expressed as occupied capacity rather than available tokens.

## Quick start

```go
package main

import (
    "fmt"
    ratelimiter "github.com/surajkumarsikhar/rate-limiter"
)

func main() {
    limiter, err := ratelimiter.NewLimiter(ratelimiter.Config{
        Algorithm:  ratelimiter.AlgorithmTokenBucket,
        Capacity:   100,
        RefillRate: 10, // requests per second
    })
    if err != nil { panic(err) }
    defer limiter.Close()

    if limiter.Allow("user123") {
        fmt.Println("request accepted")
    }
}
```

Each accepted call consumes exactly one request. Every string, including `""`, is a
valid key at the core API level. Different keys have independent quotas. See
[executable examples](example_test.go) for each constructor and middleware.

## Constructors and configuration

```go
fixed, err := ratelimiter.NewFixedWindow(time.Minute, 100)
tokens, err := ratelimiter.NewTokenBucket(100, 10, time.Minute)
log, err := ratelimiter.NewSlidingWindowLog(time.Minute, 100)
counter, err := ratelimiter.NewSlidingWindowCounter(time.Minute, 100)
leaky, err := ratelimiter.NewLeakyBucket(100, 10, time.Minute)
```

These are independent alternatives: check each returned error and call `Close()`
on every successfully created limiter. The third bucket argument is the cleanup
interval, not the replenishment period. Window constructors clean once per window.
The factory allows a custom cleanup interval for any algorithm:

```go
limiter, err := ratelimiter.NewLimiter(ratelimiter.Config{
    Algorithm:       ratelimiter.AlgorithmSlidingWindowCounter,
    Window:          time.Minute,
    Limit:           100,
    CleanupInterval: 30 * time.Second,
})
```

| Algorithm | Required fields | Fields that must be zero |
| --- | --- | --- |
| Fixed Window / Sliding Window Log / Sliding Window Counter | `Window > 0`, `Limit > 0` | `Capacity`, `RefillRate`, `LeakRate` |
| Token Bucket | `Capacity > 0`, finite `RefillRate > 0` | `Window`, `Limit`, `LeakRate` |
| Leaky Bucket | `Capacity > 0`, finite `LeakRate > 0` | `Window`, `Limit`, `RefillRate` |

`Algorithm` is required. Factory `CleanupInterval == 0` means one window for window
algorithms or one minute for buckets. Negative intervals are rejected. Bucket
constructors require an explicitly positive interval. Capacities above 2^53 are
rejected because float64 cannot account for single requests at those values.
Rates can be fractional. Floating-point rounding near bucket thresholds may delay
or advance admission slightly; no permissive epsilon is added.

The original `New(window, limit)` and `RateLimiter` name remain compatible aliases
for Fixed Window. `NewLimiter(Config)` avoids breaking that constructor. Exported
state names and `RingBuffer` remain for source compatibility; state fields are
private. `RingBuffer` is not independently concurrency-safe and negative capacity
panics like `make`. New applications should use the limiter API directly.

## HTTP middleware

```go
package main

import (
    "log"
    "net/http"
    "time"
    ratelimiter "github.com/surajkumarsikhar/rate-limiter"
)

func main() {
    limiter, err := ratelimiter.NewFixedWindow(time.Minute, 100)
    if err != nil { log.Print(err); return }
    defer limiter.Close()

    mux := http.NewServeMux()
    mux.HandleFunc("/api", func(w http.ResponseWriter, r *http.Request) {
        w.WriteHeader(http.StatusNoContent)
    })
    handler := ratelimiter.Middleware(limiter, ratelimiter.MiddlewareOptions{})(mux)
    if err := http.ListenAndServe(":8080", handler); err != nil { log.Print(err) }
}
```

Default behavior:

- Identity is the normalized peer IP in `RemoteAddr`; ports do not create new quotas.
- Rejection returns HTTP **429 Too Many Requests**.
- A missing, empty, or invalid identity returns HTTP **400 Bad Request** without
  consuming quota. Extraction errors are not exposed in the response.
- No `Retry-After` or rate-limit headers are emitted: `Limiter` has no consistent,
  accurate timing metadata across all algorithms.
- Middleware does not own the limiter; the application closes it during shutdown.

Set `MiddlewareOptions.Key` to a concurrency-safe `func(*http.Request) (string, error)`
for authenticated user IDs or API identities. Authenticate before extracting an ID;
an arbitrary client-supplied ID lets clients evade limits. Set `Rejected` to a
concurrency-safe `http.Handler` for a custom error response.

Behind a proxy, `RemoteAddr` is the proxy's IP. Configure extraction only after
validating trusted proxy addresses and the proxy's header-rewriting policy.
`X-Forwarded-For` and `Forwarded` are never trusted automatically. Nil limiters,
including typed-nil interfaces, and nil next handlers are programming errors.

## Concurrency, clocks, cleanup and shutdown

`Allow` and `Close` are safe concurrently. Each instance uses one mutex and starts
exactly one periodic cleanup worker. Never copy a limiter or use its zero value.
Constructors validate configuration before starting a goroutine. Tests use internal
clock-injection helpers which do not start workers unless explicitly requested.

`Close()` is idempotent, waits for an in-progress cleanup, and permanently stops the
worker. It preserves quota state: **`Allow` remains usable after `Close`**. Close
after the HTTP server has drained if you want automatic cleanup during shutdown.
If you keep using a closed limiter, abandoned keys remain until the instance is
discarded; `Close` does not clear the map or restart workers.

All algorithms clamp wall-clock readings to their greatest observed time, including
cleanup reads. Backward jumps freeze time-dependent recovery until time catches up;
forward jumps may restore quotas. The high-water mark survives key deletion.
Fixed and counter windows align with `time.Time.Truncate`, relative to Go's zero
time, independently of timezone. Common second/minute/hour durations align as
expected; unusual durations can differ from the original Unix-epoch alignment.
Using `time.Time` avoids Unix-nanosecond overflow for dates outside 1678-2262.

Cleanup removes fixed states after their window, counter states when neither
window contributes, log states when all accepted timestamps expire, token buckets
when full, and leaky buckets when empty. Rejected requests consume no quota;
lazy replenishment/expiration may still update state. The log allocates eight
slots initially (or the smaller limit), grows geometrically, and retains peak
capacity until that key is removed. Go maps can retain backing memory after keys
are deleted; cleanup does not guarantee immediate RSS reduction.

## Performance

Measurements use Go 1.26.4, Windows AMD64, Intel Core i3-1315U, GOMAXPROCS=8, fake
clocks, and no race instrumentation. [The benchmark report](benchmarks/README.md)
contains raw runs, historical numbers, workload definitions and regressions.
These microbenchmarks are not HTTP throughput or latency guarantees. Steady-state
accepted/rejected paths across all five algorithms report 0 B/op and 0 allocs/op;
new keys allocate, and log growth allocates.

Medians of three 200 ms runs (all times in ns/op):

| Algorithm | Accepted | Rejected | Parallel rejected | B/op | allocs/op |
| --- | ---: | ---: | ---: | ---: | ---: |
| Fixed Window | 47.35 | 36.87 | 102.80 | 0 | 0 |
| Token Bucket | 36.02 | 34.26 | 107.10 | 0 | 0 |
| Sliding Window Log | 39.99 | 29.54 | 106.00 | 0 | 0 |
| Sliding Window Counter | 42.14 | 35.65 | 111.50 | 0 | 0 |
| Leaky Bucket | 34.87 | 32.34 | 108.70 | 0 | 0 |

```sh
go test '-run=^$' '-bench=.' -benchmem '-benchtime=100000x' -count=3
```

## Limits and release scope

There is no distributed coordination, persistence, hard key-count cap, eviction
policy, fairness guarantee, queued shaping, weighted request cost, public clock
hook, dynamic reconfiguration, or introspection API. Adversarial key cardinality
can exhaust memory before cleanup. A single mutex and full cleanup scans can add
latency under contention. Choose trusted bounded identities and realistic quotas.
Very small cleanup intervals add scheduling overhead. Huge log quotas can still
use substantial memory when traffic fills them. Host clock jumps affect quotas.

v0.x permits documented API evolution; v1.0 will establish stronger compatibility
guarantees. This release keeps existing constructors and public names where practical.

## Development and contributing

```sh
go test ./...
go test -race ./... -timeout 30s
go test ./... -cover
go vet ./...
go mod tidy
gofmt -w *.go
```

In PowerShell, expand file names explicitly:

```powershell
gofmt -w (Get-ChildItem -Filter '*.go' | Select-Object -ExpandProperty FullName)
# If GCC is installed by MSYS2 but absent from the current PATH:
$env:PATH = 'C:\msys64\ucrt64\bin;' + $env:PATH
go test -race ./... -timeout 30s
```

See [CONTRIBUTING.md](CONTRIBUTING.md), [CHANGELOG.md](CHANGELOG.md), and the
[release checklist](RELEASE_CHECKLIST.md). CI checks formatting, module tidiness,
unit tests, vet, and Linux race detection on the minimum and development Go lines.

## Roadmap

- v0.2: measured performance improvements and additional configuration.
- v0.3: Redis-backed distributed limiting.
- v0.4: metrics and observability.
- v0.5: interactive algorithm playground.
- Later: NPM SDK and investigation of adaptive limiting.
- v1.0: stable API and compatibility guarantees.

These are plans, not features of v0.1.0.

## License

[MIT](LICENSE). No previous license was present; MIT is the proposed permissive
license included with this initial release preparation, subject to maintainer review
before publication.
