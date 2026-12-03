package ratelimiter

import (
	"fmt"
	"sync"
	"time"
)

type SlidingWindowCounter struct {
	windowDuration time.Duration
	maxAllowedReq  int
	userStates     map[string]*SlidingWindowCounterState
	now            func() time.Time
	mu             sync.Mutex
}

type SlidingWindowCounterState struct {
	windowId      int64
	previousCount int
	currentCount  int
}

func NewSlidingWindowCounter(
	windowDuration time.Duration,
	maxAllowedReq int,
) (*SlidingWindowCounter, error) {
	return newSlidingWindowCounterWithClock(
		windowDuration,
		maxAllowedReq,
		time.Now,
	)
}

func newSlidingWindowCounterWithClock(
	windowDuration time.Duration,
	maxAllowedReq int,
	now func() time.Time,
) (*SlidingWindowCounter, error) {

	if windowDuration <= 0 {
		return nil, fmt.Errorf("window duration must be positive")
	}

	if maxAllowedReq <= 0 {
		return nil, fmt.Errorf("maximum requests must be positive")
	}

	if now == nil {
		return nil, fmt.Errorf("now cannot be nil")
	}

	return &SlidingWindowCounter{
		windowDuration: windowDuration,
		maxAllowedReq:  maxAllowedReq,
		now:            now,
		userStates:     make(map[string]*SlidingWindowCounterState),
	}, nil
}
