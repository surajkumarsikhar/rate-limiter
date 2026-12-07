package ratelimiter

import (
	"fmt"
	"math"
	"time"
)

// Limiter admits one request per Allow call. Implementations are safe for
// concurrent use, but must not be copied. Close stops automatic cleanup only.
type Limiter interface {
	Allow(key string) bool
	Close()
}

// Algorithm selects the accounting strategy. The zero value is invalid.
type Algorithm string

const (
	// AlgorithmFixedWindow uses aligned, nonoverlapping quotas.
	AlgorithmFixedWindow Algorithm = "fixed-window"
	// AlgorithmTokenBucket allows bursts with continuous token replenishment.
	AlgorithmTokenBucket Algorithm = "token-bucket"
	// AlgorithmSlidingWindowLog enforces an exact rolling quota.
	AlgorithmSlidingWindowLog Algorithm = "sliding-window-log"
	// AlgorithmSlidingWindowCounter estimates rolling usage with two counts.
	AlgorithmSlidingWindowCounter Algorithm = "sliding-window-counter"
	// AlgorithmLeakyBucket polices requests using continuously draining load.
	AlgorithmLeakyBucket Algorithm = "leaky-bucket"
)

// Config selects exactly one algorithm. Window algorithms require Window and
// Limit; buckets require Capacity and their respective rate in requests/second.
// Fields belonging to other algorithms must be zero. CleanupInterval defaults
// to Window for window algorithms and one minute for buckets; negative is invalid.
// Use algorithm-specific constructors when a factory is unnecessary.
type Config struct {
	Algorithm       Algorithm
	Window          time.Duration
	Limit           int
	Capacity        int
	RefillRate      float64
	LeakRate        float64
	CleanupInterval time.Duration
}

// NewLimiter validates config and starts one cleanup worker on success.
func NewLimiter(c Config) (Limiter, error) {
	return newConfigured(c, time.Now, true)
}

func newConfigured(c Config, now func() time.Time, automatic bool) (Limiter, error) {
	if c.CleanupInterval < 0 {
		return nil, fmt.Errorf("ratelimiter: cleanup interval must not be negative")
	}
	interval := c.CleanupInterval
	var limiter Limiter
	var life *lifecycle
	var cleanup func()
	switch c.Algorithm {
	case AlgorithmFixedWindow, AlgorithmSlidingWindowLog, AlgorithmSlidingWindowCounter:
		if c.Capacity != 0 || c.RefillRate != 0 || c.LeakRate != 0 {
			return nil, fmt.Errorf("ratelimiter: bucket fields are invalid for a window algorithm")
		}
		if interval == 0 {
			interval = c.Window
		}
		switch c.Algorithm {
		case AlgorithmFixedWindow:
			r, err := newWithClock(c.Window, c.Limit, now)
			if err != nil {
				return nil, err
			}
			limiter, life, cleanup = r, &r.lifecycle, r.cleanup
		case AlgorithmSlidingWindowLog:
			r, err := newSlidingWindowLogWithClock(c.Window, c.Limit, now)
			if err != nil {
				return nil, err
			}
			limiter, life, cleanup = r, &r.lifecycle, r.cleanup
		case AlgorithmSlidingWindowCounter:
			r, err := newSlidingWindowCounterWithClock(c.Window, c.Limit, now)
			if err != nil {
				return nil, err
			}
			limiter, life, cleanup = r, &r.lifecycle, r.cleanup
		}
	case AlgorithmTokenBucket, AlgorithmLeakyBucket:
		if c.Window != 0 || c.Limit != 0 {
			return nil, fmt.Errorf("ratelimiter: window fields are invalid for a bucket algorithm")
		}
		if interval == 0 {
			interval = time.Minute
		}
		if c.Algorithm == AlgorithmTokenBucket {
			if c.LeakRate != 0 {
				return nil, fmt.Errorf("ratelimiter: LeakRate is invalid for a token bucket")
			}
			r, err := newTokenBucketWithClock(c.Capacity, c.RefillRate, interval, now)
			if err != nil {
				return nil, err
			}
			limiter, life, cleanup = r, &r.lifecycle, r.cleanup
		} else {
			if c.RefillRate != 0 {
				return nil, fmt.Errorf("ratelimiter: RefillRate is invalid for a leaky bucket")
			}
			r, err := newLeakyBucketWithClock(c.Capacity, c.LeakRate, interval, now)
			if err != nil {
				return nil, err
			}
			limiter, life, cleanup = r, &r.lifecycle, r.cleanup
		}
	default:
		return nil, fmt.Errorf("ratelimiter: unknown algorithm %q", c.Algorithm)
	}
	if automatic {
		life.start(interval, cleanup)
	}
	return limiter, nil
}

func validateWindow(window time.Duration, limit int, now func() time.Time) error {
	if window <= 0 {
		return fmt.Errorf("ratelimiter: window must be positive")
	}
	if limit <= 0 {
		return fmt.Errorf("ratelimiter: limit must be positive")
	}
	if now == nil {
		return fmt.Errorf("ratelimiter: clock must not be nil")
	}
	return nil
}

func validateBucket(capacity int, rate float64, interval time.Duration, now func() time.Time) error {
	// Above 2^53, float64 cannot account for individual requests exactly.
	if capacity <= 0 || uint64(capacity) > 1<<53 {
		return fmt.Errorf("ratelimiter: capacity must be between 1 and 2^53")
	}
	if rate <= 0 || math.IsNaN(rate) || math.IsInf(rate, 0) {
		return fmt.Errorf("ratelimiter: rate must be positive and finite")
	}
	if interval <= 0 {
		return fmt.Errorf("ratelimiter: cleanup interval must be positive")
	}
	if now == nil {
		return fmt.Errorf("ratelimiter: clock must not be nil")
	}
	return nil
}

var (
	_ Limiter = (*FixedWindow)(nil)
	_ Limiter = (*TokenBucket)(nil)
	_ Limiter = (*SlidingWindowLog)(nil)
	_ Limiter = (*SlidingWindowCounter)(nil)
	_ Limiter = (*LeakyBucket)(nil)
)
