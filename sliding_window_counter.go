package ratelimiter

import (
	"math/bits"
	"sync"
	"time"
)

// SlidingWindowCounter estimates rolling usage with two weighted window counts.
// It is approximate, not an exact rolling quota. Do not copy after construction.
type SlidingWindowCounter struct {
	lifecycle
	clock          limiterClock
	windowDuration time.Duration
	maxAllowedReq  int
	userStates     map[string]*SlidingWindowCounterState
	mu             sync.Mutex
}

// SlidingWindowCounterState holds private window accounting.
// Deprecated: state is an implementation detail and cannot be configured.
type SlidingWindowCounterState struct {
	windowStart   time.Time
	previousCount int
	currentCount  int
}

// NewSlidingWindowCounter constructs an approximate rolling-window limiter.
func NewSlidingWindowCounter(windowDuration time.Duration, maxAllowedReq int) (*SlidingWindowCounter, error) {
	s, err := newSlidingWindowCounterWithClock(windowDuration, maxAllowedReq, time.Now)
	if err != nil {
		return nil, err
	}
	s.startCleanup()
	return s, nil
}

func newSlidingWindowCounterWithClock(windowDuration time.Duration, maxAllowedReq int, now func() time.Time) (*SlidingWindowCounter, error) {
	if err := validateWindow(windowDuration, maxAllowedReq, now); err != nil {
		return nil, err
	}
	return &SlidingWindowCounter{clock: limiterClock{now: now}, windowDuration: windowDuration,
		maxAllowedReq: maxAllowedReq, userStates: make(map[string]*SlidingWindowCounterState)}, nil
}

func (s *SlidingWindowCounter) rotate(state *SlidingWindowCounterState, start time.Time) {
	if !start.After(state.windowStart) {
		return
	}
	// Adding once avoids overflow from multiplying duration by two.
	if start.Equal(state.windowStart.Add(s.windowDuration)) {
		state.previousCount = state.currentCount
	} else {
		state.previousCount = 0
	}
	state.currentCount, state.windowStart = 0, start
}

// Allow admits a request only if the weighted estimate plus one fits the quota.
func (s *SlidingWindowCounter) Allow(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.clock.read()
	start := now.Truncate(s.windowDuration)
	state := s.userStates[key]
	if state == nil {
		state = &SlidingWindowCounterState{windowStart: start}
		s.userStates[key] = state
	}
	s.rotate(state, start)
	if state.currentCount >= s.maxAllowedReq {
		return false
	}
	// Compare previous*(duration-elapsed) <= (limit-current-1)*duration
	// with full-width products, avoiding rounding and integer overflow.
	remaining := s.windowDuration - now.Sub(start)
	lh, ll := bits.Mul64(uint64(state.previousCount), uint64(remaining))
	rh, rl := bits.Mul64(uint64(s.maxAllowedReq-state.currentCount-1), uint64(s.windowDuration))
	if lh > rh || (lh == rh && ll > rl) {
		return false
	}
	state.currentCount++
	return true
}

func (s *SlidingWindowCounter) cleanup() {
	s.mu.Lock()
	defer s.mu.Unlock()
	start := s.clock.read().Truncate(s.windowDuration)
	for key, state := range s.userStates {
		s.rotate(state, start)
		if state.previousCount == 0 && state.currentCount == 0 {
			delete(s.userStates, key)
		}
	}
}

func (s *SlidingWindowCounter) startCleanup() { s.lifecycle.start(s.windowDuration, s.cleanup) }
