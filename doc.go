// Package ratelimiter provides concurrency-safe, in-memory admission control.
//
// Choose FixedWindow, TokenBucket, SlidingWindowLog, SlidingWindowCounter, or
// LeakyBucket using an algorithm-specific constructor or NewLimiter. The common
// Limiter interface exposes Allow and Close. An accepted request consumes one
// unit; rejected requests do not consume quota. All strings are valid keys.
//
// Constructors start one cleanup worker. Call Close to stop it and wait for any
// running cleanup. Close is idempotent and safe concurrently with Allow. Allow
// continues to work after Close, but abandoned keys are no longer reclaimed
// automatically. Instances must not be copied and their zero values are invalid.
//
// Fixed and counter windows align using time.Time.Truncate, relative to Go's
// zero time. Log windows are (now-window, now]. Each limiter clamps wall-clock
// readings to its greatest observed time; backward jumps freeze time-dependent
// replenishment until the clock catches up. Forward jumps can restore quotas.
//
// Each limiter has one mutex and a per-key map. Cleanup removes only state that
// has no remaining quota effect. This is process-local state with no hard key
// count bound, persistence, fairness guarantee, or distributed coordination.
// SlidingWindowCounter is approximate. LeakyBucket performs immediate admission
// control, not asynchronous queueing or traffic shaping.
//
// Middleware adapts any Limiter to net/http. Its default identity is the peer IP
// from RemoteAddr, never a forwarded header. Configure trusted application
// identities or a proxy-aware KeyFunc only after validating the trust boundary.
package ratelimiter
