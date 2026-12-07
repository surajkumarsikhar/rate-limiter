package ratelimiter

import (
	"math"
	"sync"
	"time"
)

// LeakyBucket is a non-blocking admission controller. Accepted requests add one
// unit of load, which drains lazily. It neither queues nor schedules requests.
// Use NewLeakyBucket; the zero value is not usable. Do not copy it.
type LeakyBucket struct {
	lifecycle
	clock           limiterClock
	capacity        int
	leakRate        float64
	cleanupInterval time.Duration
	userStates      map[string]*leakyBucketState
	mu              sync.Mutex
}

type leakyBucketState struct {
	load      float64
	lastDrain time.Time
}

// NewLeakyBucket constructs a bucket with a positive capacity, leak rate in
// requests/second, and cleanup interval. Rates must be finite; capacity <= 2^53.
func NewLeakyBucket(capacity int, leakRate float64, cleanupInterval time.Duration) (*LeakyBucket, error) {
	l, err := newLeakyBucketWithClock(capacity, leakRate, cleanupInterval, time.Now)
	if err != nil {
		return nil, err
	}
	l.startCleanup()
	return l, nil
}

func newLeakyBucketWithClock(capacity int, leakRate float64, cleanupInterval time.Duration, now func() time.Time) (*LeakyBucket, error) {
	if err := validateBucket(capacity, leakRate, cleanupInterval, now); err != nil {
		return nil, err
	}
	return &LeakyBucket{clock: limiterClock{now: now}, capacity: capacity, leakRate: leakRate,
		cleanupInterval: cleanupInterval, userStates: make(map[string]*leakyBucketState)}, nil
}

// Allow immediately admits a request only if one full unit of capacity is free.
func (l *LeakyBucket) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.clock.read()
	state := l.userStates[key]
	if state == nil {
		state = &leakyBucketState{lastDrain: now}
		l.userStates[key] = state
	}
	l.drain(state, now)
	// Subtraction avoids rounding load+1 down at very large capacities.
	if state.load > float64(l.capacity)-1 {
		return false
	}
	state.load++
	return true
}

func (l *LeakyBucket) drain(state *leakyBucketState, now time.Time) {
	elapsed := now.Sub(state.lastDrain).Seconds()
	if elapsed <= 0 {
		return
	}
	state.load = math.Max(0, state.load-elapsed*l.leakRate)
	state.lastDrain = now
}

func (l *LeakyBucket) cleanup() {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.clock.read()
	for key, state := range l.userStates {
		l.drain(state, now)
		if state.load == 0 {
			delete(l.userStates, key)
		}
	}
}

func (l *LeakyBucket) startCleanup() { l.lifecycle.start(l.cleanupInterval, l.cleanup) }
