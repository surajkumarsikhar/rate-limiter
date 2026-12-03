package ratelimiter

import (
	"context"
	"fmt"
	"sync"
	"time"
)

type SlidingWindowLog struct {
	windowDuration time.Duration
	maxAllowedReq  int
	userStates     map[string]*SlidingWindowLogState
	now            func() time.Time
	mu             sync.Mutex
	cancel         context.CancelFunc
	wg             sync.WaitGroup
}

type SlidingWindowLogState struct {
	timestamps *RingBuffer[time.Time]
}

func NewSlidingWindowLog(windowDuration time.Duration, maxAllowedReq int) (*SlidingWindowLog, error) {
	s, err := newSlidingWindowLogWithClock(windowDuration, maxAllowedReq, time.Now)
	if err != nil {
		return nil, err
	}
	s.startCleanup()
	return s, nil
}

func newSlidingWindowLogWithClock(windowDuration time.Duration, maxAllowedReq int, now func() time.Time) (*SlidingWindowLog, error) {
	if windowDuration <= 0 {
		return nil, fmt.Errorf("window duration should be greater than zero")
	}
	if maxAllowedReq <= 0 {
		return nil, fmt.Errorf("maximum allowed request should be greater than zero")
	}
	if now == nil {
		return nil, fmt.Errorf("now cannot be nil")
	}

	s := SlidingWindowLog{}
	s.now = now
	s.windowDuration = windowDuration
	s.maxAllowedReq = maxAllowedReq
	s.userStates = make(map[string]*SlidingWindowLogState)
	return &s, nil
}

func (s *SlidingWindowLog) Allow(userId string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	currentTime := s.now()
	cutoff := currentTime.Add(-s.windowDuration)
	state, exists := s.userStates[userId]

	if !exists {
		state = &SlidingWindowLogState{
			timestamps: NewRingBuffer[time.Time](s.maxAllowedReq),
		}
		s.userStates[userId] = state
	}
	removeExpired(state, cutoff)
	return state.timestamps.Push(currentTime)
}
func removeExpired(state *SlidingWindowLogState, cutoff time.Time) {
	for {
		oldest, ok := state.timestamps.Peek()

		if !ok || oldest.After(cutoff) {
			break
		}

		state.timestamps.Pop()
	}
}

func (s *SlidingWindowLog) cleanup() {
	s.mu.Lock()
	defer s.mu.Unlock()

	currentTime := s.now()
	cutoff := currentTime.Add(-s.windowDuration)

	for userId, state := range s.userStates {
		removeExpired(state, cutoff)
		if state.timestamps.Len() == 0 {
			delete(s.userStates, userId)
		}
	}
}

func (t *SlidingWindowLog) startCleanup() {
	ctx, cancel := context.WithCancel(context.Background())
	t.cancel = cancel

	t.wg.Add(1)

	go func() {
		defer t.wg.Done()
		worker(ctx, t.windowDuration, t.cleanup)
	}()
}
func (s *SlidingWindowLog) Close() {
	if s.cancel == nil {
		return
	}

	s.cancel()
	s.wg.Wait()
}
