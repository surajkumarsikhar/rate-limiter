package ratelimiter

import (
	"context"
	"fmt"
	"math"
	"sync"
	"time"
)

type TokenBucket struct {
	maximumCapacity int
	refillRate      float64
	userStates      map[string]*TokenBucketState
	now             func() time.Time
	cleanupInterval time.Duration
	mu              sync.Mutex
	cancel          context.CancelFunc
	wg              sync.WaitGroup
}

type TokenBucketState struct {
	availableToken float64
	lastRefillTime time.Time
}

func NewTokenBucket(
	maximumCapacity int,
	refillRate float64,
	cleanupInterval time.Duration,
) (*TokenBucket, error) {
	t, err := newTokenBucketWithClock(maximumCapacity, refillRate, cleanupInterval, time.Now)
	if err != nil {
		return nil, err
	}
	t.startCleanup()
	return t, nil
}

func newTokenBucketWithClock(
	maximumCapacity int,
	refillRate float64,
	cleanupInterval time.Duration,
	now func() time.Time,
) (*TokenBucket, error) {
	if maximumCapacity <= 0 {
		return nil, fmt.Errorf("maximum capacity should be greater than zero")
	}
	if refillRate <= 0 || math.IsNaN(refillRate) || math.IsInf(refillRate, 0) {
		return nil, fmt.Errorf("refill rate should be a valid float")
	}
	if now == nil {
		return nil, fmt.Errorf("now cannot be nil")
	}
	if cleanupInterval <= 0 {
		return nil, fmt.Errorf("cleanup interval must be greater than zero")
	}
	t := TokenBucket{}
	t.now = now
	t.maximumCapacity = maximumCapacity
	t.refillRate = refillRate
	t.cleanupInterval = cleanupInterval
	t.userStates = make(map[string]*TokenBucketState)
	return &t, nil
}

func (t *TokenBucket) Allow(userId string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	currentTime := t.now()

	state, exists := t.userStates[userId]
	if !exists {
		state = &TokenBucketState{
			availableToken: float64(t.maximumCapacity),
			lastRefillTime: currentTime,
		}

		t.userStates[userId] = state
	}
	t.refill(state, currentTime)
	if state.availableToken >= 1.0 {
		state.availableToken--
		return true
	}
	return false
}
func (t *TokenBucket) refill(
	state *TokenBucketState,
	currentTime time.Time,
) {
	elapsed := currentTime.Sub(state.lastRefillTime).Seconds()

	if elapsed <= 0 {
		return
	}
	newTokens := elapsed * t.refillRate
	state.availableToken = math.Min(
		float64(t.maximumCapacity),
		state.availableToken+newTokens,
	)
	state.lastRefillTime = currentTime
}

func (t *TokenBucket) cleanup() {
	t.mu.Lock()
	defer t.mu.Unlock()

	currentTime := t.now()

	for userId, state := range t.userStates {
		t.refill(state, currentTime)
		if state.availableToken >= float64(t.maximumCapacity) &&
			!currentTime.Before(state.lastRefillTime) {
			delete(t.userStates, userId)
		}
	}
}

func (t *TokenBucket) startCleanup() {
	ctx, cancel := context.WithCancel(context.Background())
	t.cancel = cancel

	t.wg.Add(1)

	go func() {
		defer t.wg.Done()
		worker(ctx, t.cleanupInterval, t.cleanup)
	}()
}

func (t *TokenBucket) Close() {
	if t.cancel == nil {
		return
	}
	t.cancel()
	t.wg.Wait()
}
