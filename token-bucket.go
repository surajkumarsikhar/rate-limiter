package ratelimiter

import (
	"math"
	"sync"
	"time"
)

// TokenBucket admits bursts up to capacity and refills lazily at a constant rate.
// Use NewTokenBucket; the zero value is not usable. Do not copy it.
type TokenBucket struct {
	lifecycle
	clock           limiterClock
	maximumCapacity int
	refillRate      float64
	userStates      map[string]*TokenBucketState
	cleanupInterval time.Duration
	mu              sync.Mutex
}

// TokenBucketState holds private token accounting.
// Deprecated: state is an implementation detail and cannot be configured.
type TokenBucketState struct {
	availableToken float64
	lastRefillTime time.Time
}

// NewTokenBucket constructs a bucket with a positive capacity, refill rate in
// tokens/second, and cleanup interval. Rates must be finite; capacity <= 2^53.
func NewTokenBucket(maximumCapacity int, refillRate float64, cleanupInterval time.Duration) (*TokenBucket, error) {
	t, err := newTokenBucketWithClock(maximumCapacity, refillRate, cleanupInterval, time.Now)
	if err != nil {
		return nil, err
	}
	t.startCleanup()
	return t, nil
}

func newTokenBucketWithClock(maximumCapacity int, refillRate float64, cleanupInterval time.Duration, now func() time.Time) (*TokenBucket, error) {
	if err := validateBucket(maximumCapacity, refillRate, cleanupInterval, now); err != nil {
		return nil, err
	}
	return &TokenBucket{clock: limiterClock{now: now}, maximumCapacity: maximumCapacity,
		refillRate: refillRate, cleanupInterval: cleanupInterval, userStates: make(map[string]*TokenBucketState)}, nil
}

// Allow consumes one token if at least one is available for key.
func (t *TokenBucket) Allow(key string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.clock.read()
	state := t.userStates[key]
	if state == nil {
		state = &TokenBucketState{availableToken: float64(t.maximumCapacity), lastRefillTime: now}
		t.userStates[key] = state
	}
	t.refill(state, now)
	if state.availableToken < 1 {
		return false
	}
	state.availableToken--
	return true
}

func (t *TokenBucket) refill(state *TokenBucketState, now time.Time) {
	elapsed := now.Sub(state.lastRefillTime).Seconds()
	if elapsed <= 0 {
		return
	}
	state.availableToken = math.Min(float64(t.maximumCapacity), state.availableToken+elapsed*t.refillRate)
	state.lastRefillTime = now
}

func (t *TokenBucket) cleanup() {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.clock.read()
	for key, state := range t.userStates {
		t.refill(state, now)
		if state.availableToken >= float64(t.maximumCapacity) {
			delete(t.userStates, key)
		}
	}
}

func (t *TokenBucket) startCleanup() { t.lifecycle.start(t.cleanupInterval, t.cleanup) }
