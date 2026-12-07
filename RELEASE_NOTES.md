# v0.1.0 release notes

Initial release of a dependency-free, process-local Go rate limiter. Requires Go
1.22 or newer.

- Five algorithms: Fixed Window, Token Bucket, Sliding Window Log, Sliding Window
  Counter, and non-blocking Leaky Bucket.
- Common `Limiter` interface, validated factory configuration, and individual
  constructors. Existing `New(window, limit)` and `RateLimiter` remain compatible.
- One cleanup worker per instance, concurrent idempotent shutdown, and consistent
  backward-clock handling. `Close` stops cleanup; `Allow` remains usable.
- Standard net/http middleware with configurable identities and rejection handlers.
  Defaults to peer IP, HTTP 429 for quota rejection, and HTTP 400 for invalid identity.
- Lazy log-buffer allocation, overflow-safe window accounting, and exact arithmetic
  for the counter's weighted admission comparison.
- Deterministic and concurrent tests, executable examples, CI and reproducible
  benchmark reports. Local race tests pass on Go 1.22.12 and Go 1.26.4.

Sliding Window Counter is approximate. Leaky Bucket does not queue or shape traffic.
State is in memory in one process, with no hard identity-count cap. Fixed/counter
window alignment now uses Go zero-time truncation; unusual durations can have
changed boundaries. Clock protection and lazy allocation have documented performance
costs; steady-state operations measured zero allocations.

After this tag is published:

```sh
go get github.com/surajkumarsikhar/rate-limiter@v0.1.0
```

See README.md for examples, CHANGELOG.md for compatibility notes, and
benchmarks/README.md for measurements and methodology. The prepared release includes
an MIT license for maintainer review. These notes describe the local release
candidate until the owner authorizes publication.
