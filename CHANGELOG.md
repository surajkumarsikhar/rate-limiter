# Changelog

## v0.1.0 - prepared, not yet published

### Added

- Sliding Window Counter with weighted admission and overflow-safe arithmetic.
- Non-blocking Leaky Bucket with fractional lazy draining.
- Shared `Limiter` interface and strict `NewLimiter(Config)` factory.
- `NewFixedWindow` and the descriptive `FixedWindow` type.
- Standard net/http middleware, configurable identities and rejection handler.
- Deterministic edge-case tests, concurrent lifecycle tests, executable examples,
  comparable bounded benchmarks, CI, package documentation, and MIT license draft.

### Fixed

- Repeated cleanup initialization could overwrite cancellation and leak workers.
- Backward clocks could reset fixed-window quotas or disorder log timestamps.
- Window arithmetic relied on overflowing Unix nanoseconds outside its range.
- Sliding Window Log allocated the entire limit for each new identity.
- Bucket capacities beyond float64 single-request precision are now rejected.

### Compatibility and semantics

- Existing `New(window, limit)`, `RateLimiter`, bucket/log constructors, exported
  state names and `RingBuffer` remain available. State fields remain private.
- `Close` is safe concurrently and leaves `Allow` usable; it stops cleanup only.
- Fixed/counter alignment uses Go zero-time truncation instead of Unix-epoch
  division. Unusual durations and pre-epoch dates can have different boundaries.
- All algorithms freeze effective wall time during backward clock movement.
- Counter estimates are approximate; Leaky Bucket is a policer, not a queue.
- The module path is `github.com/surajkumarsikhar/rate-limiter`; minimum Go is 1.22.
