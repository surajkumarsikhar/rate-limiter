package ratelimiter

import (
	"sync"
	"time"
)

// SlidingWindowLog enforces an exact rolling quota using accepted timestamps.
// Use NewSlidingWindowLog; the zero value is not usable. Do not copy it.
type SlidingWindowLog struct {
	lifecycle
	clock          limiterClock
	windowDuration time.Duration
	maxAllowedReq  int
	userStates     map[string]*SlidingWindowLogState
	mu             sync.Mutex
}

// SlidingWindowLogState holds private timestamp accounting.
// Deprecated: state is an implementation detail and cannot be configured.
type SlidingWindowLogState struct{ timestamps *RingBuffer[time.Time] }

// NewSlidingWindowLog constructs an exact rolling-window limiter.
func NewSlidingWindowLog(windowDuration time.Duration, maxAllowedReq int) (*SlidingWindowLog, error) {
	s, err := newSlidingWindowLogWithClock(windowDuration, maxAllowedReq, time.Now)
	if err != nil {
		return nil, err
	}
	s.startCleanup()
	return s, nil
}

func newSlidingWindowLogWithClock(windowDuration time.Duration, maxAllowedReq int, now func() time.Time) (*SlidingWindowLog, error) {
	if err := validateWindow(windowDuration, maxAllowedReq, now); err != nil {
		return nil, err
	}
	return &SlidingWindowLog{clock: limiterClock{now: now}, windowDuration: windowDuration,
		maxAllowedReq: maxAllowedReq, userStates: make(map[string]*SlidingWindowLogState)}, nil
}

// Allow admits a request if fewer than the limit were accepted in (now-window, now].
func (s *SlidingWindowLog) Allow(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.clock.read()
	state := s.userStates[key]
	if state == nil {
		// Allocate for observed usage, not the entire configured quota.
		capacity := s.maxAllowedReq
		if capacity > 8 {
			capacity = 8
		}
		state = &SlidingWindowLogState{timestamps: NewRingBuffer[time.Time](capacity)}
		s.userStates[key] = state
	}
	removeExpired(state, now.Add(-s.windowDuration))
	if state.timestamps.Len() == s.maxAllowedReq {
		return false
	}
	if state.timestamps.Len() == state.timestamps.Cap() {
		capacity := state.timestamps.Cap()
		if capacity > s.maxAllowedReq-capacity {
			capacity = s.maxAllowedReq
		} else {
			capacity *= 2
		}
		state.timestamps.grow(capacity)
	}
	return state.timestamps.Push(now)
}

func removeExpired(state *SlidingWindowLogState, cutoff time.Time) {
	for {
		oldest, ok := state.timestamps.Peek()
		if !ok || oldest.After(cutoff) {
			return
		}
		state.timestamps.Pop()
	}
}

func (s *SlidingWindowLog) cleanup() {
	s.mu.Lock()
	defer s.mu.Unlock()
	cutoff := s.clock.read().Add(-s.windowDuration)
	for key, state := range s.userStates {
		removeExpired(state, cutoff)
		if state.timestamps.Len() == 0 {
			delete(s.userStates, key)
		}
	}
}

func (s *SlidingWindowLog) startCleanup() { s.lifecycle.start(s.windowDuration, s.cleanup) }
