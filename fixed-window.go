package ratelimiter

import (
	"context"
	"fmt"
	"sync"
	"time"
)

type RateLimiter struct {
	windowDuration time.Duration
	maximumRequest int
	userStates     map[string]*UserState
	now            func() time.Time
	mu             sync.Mutex
	cancel         context.CancelFunc
	wg             sync.WaitGroup
}

type UserState struct {
	windowId         int64
	remainingRequest int
}

func New(windowDuration time.Duration, maximumRequest int) (*RateLimiter, error) {
	r, err := newWithClock(windowDuration, maximumRequest, time.Now)
	if err != nil {
		return nil, err
	}
	r.startCleanup()
	return r, nil
}

func (r *RateLimiter) Allow(userId string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	currTime := r.now().UnixNano()
	value := int64(r.windowDuration)
	windowId := currTime / value

	userState, ok := r.userStates[userId]
	if !ok {
		r.userStates[userId] = &UserState{
			windowId:         windowId,
			remainingRequest: r.maximumRequest - 1,
		}
		return true
	}

	if userState.windowId == windowId {
		if userState.remainingRequest <= 0 {
			return false
		} else {
			userState.remainingRequest--
			return true
		}
	} else {
		userState.windowId = windowId
		userState.remainingRequest = r.maximumRequest - 1
		return true
	}
}

func (r *RateLimiter) cleanup() {
	r.mu.Lock()
	defer r.mu.Unlock()
	currTime := r.now().UnixNano()
	value := int64(r.windowDuration)
	windowId := currTime / value

	for key, userMap := range r.userStates {
		if userMap.windowId < windowId {
			delete(r.userStates, key)
		}
	}
}

func (r *RateLimiter) startCleanup() {
	ctx, cancel := context.WithCancel(context.Background())
	r.cancel = cancel

	r.wg.Add(1)

	go func() {
		defer r.wg.Done()
		worker(ctx, r.windowDuration, r.cleanup)
	}()
}

func (r *RateLimiter) Close() {
	if r.cancel == nil {
		return
	}
	r.cancel()
	r.wg.Wait()
}

func newWithClock(
	windowDuration time.Duration,
	maximumRequest int,
	now func() time.Time,
) (*RateLimiter, error) {

	if windowDuration <= 0 {
		return nil, fmt.Errorf("window duration should be greater than zero")
	}
	if maximumRequest <= 0 {
		return nil, fmt.Errorf("maximum request should be greater than zero")
	}
	if now == nil {
		return nil, fmt.Errorf("now cannot be nil")
	}

	r := RateLimiter{}
	r.now = now
	r.windowDuration = windowDuration
	r.maximumRequest = maximumRequest
	r.userStates = make(map[string]*UserState)
	return &r, nil
}
