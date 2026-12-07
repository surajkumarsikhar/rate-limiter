package ratelimiter

import (
	"sync"
	"time"
)

// FixedWindow enforces a quota in aligned, nonoverlapping windows.
// Construct with NewFixedWindow; the zero value is not usable. Do not copy it.
type FixedWindow struct {
	lifecycle
	clock          limiterClock
	windowDuration time.Duration
	maximumRequest int
	userStates     map[string]*UserState
	mu             sync.Mutex
}

// RateLimiter is the original name for FixedWindow.
// Deprecated: use FixedWindow.
type RateLimiter = FixedWindow

// UserState holds private fixed-window accounting.
// Deprecated: state is an implementation detail and cannot be configured.
type UserState struct {
	windowStart      time.Time
	remainingRequest int
}

// New constructs a FixedWindow and starts automatic cleanup.
// Retained for compatibility; use NewFixedWindow or NewLimiter for new code.
func New(windowDuration time.Duration, maximumRequest int) (*FixedWindow, error) {
	return NewFixedWindow(windowDuration, maximumRequest)
}

// NewFixedWindow constructs a limiter with cleanup once per window.
func NewFixedWindow(windowDuration time.Duration, maximumRequest int) (*FixedWindow, error) {
	r, err := newWithClock(windowDuration, maximumRequest, time.Now)
	if err != nil {
		return nil, err
	}
	r.startCleanup()
	return r, nil
}

func newWithClock(windowDuration time.Duration, maximumRequest int, now func() time.Time) (*FixedWindow, error) {
	if err := validateWindow(windowDuration, maximumRequest, now); err != nil {
		return nil, err
	}
	return &FixedWindow{clock: limiterClock{now: now}, windowDuration: windowDuration,
		maximumRequest: maximumRequest, userStates: make(map[string]*UserState)}, nil
}

// Allow consumes one request for key if its window has capacity.
// Every string, including the empty string, is a valid independent key.
func (r *FixedWindow) Allow(key string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	start := r.clock.read().Truncate(r.windowDuration)
	state := r.userStates[key]
	if state == nil {
		state = &UserState{windowStart: start, remainingRequest: r.maximumRequest}
		r.userStates[key] = state
	} else if start.After(state.windowStart) {
		state.windowStart, state.remainingRequest = start, r.maximumRequest
	}
	if state.remainingRequest == 0 {
		return false
	}
	state.remainingRequest--
	return true
}

func (r *FixedWindow) cleanup() {
	r.mu.Lock()
	defer r.mu.Unlock()
	start := r.clock.read().Truncate(r.windowDuration)
	for key, state := range r.userStates {
		if state.windowStart.Before(start) {
			delete(r.userStates, key)
		}
	}
}

func (r *FixedWindow) startCleanup() { r.lifecycle.start(r.windowDuration, r.cleanup) }
