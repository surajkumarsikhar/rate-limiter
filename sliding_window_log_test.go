package ratelimiter

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSlidingWindowLog(t *testing.T) {
	startTime := time.Unix(0, 0)
	currentTime := startTime

	limiter, err := newSlidingWindowLogWithClock(
		10*time.Second,
		3,
		func() time.Time {
			return currentTime
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name          string
		elapsed       time.Duration
		expected      bool
		expectedCount int
	}{
		{"first request", 0, true, 1},
		{"second request", 2 * time.Second, true, 2},
		{"third request", 4 * time.Second, true, 3},
		{"quota exhausted", 5 * time.Second, false, 3},
		{"before boundary", 9 * time.Second, false, 3},
		{"first request expires", 10 * time.Second, true, 3},
		{"quota exhausted again", 11 * time.Second, false, 3},
		{"second request expires", 12 * time.Second, true, 3},
		{"all requests expired", 30 * time.Second, true, 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			currentTime = startTime.Add(tt.elapsed)

			allowed := limiter.Allow("user1")

			if allowed != tt.expected {
				t.Errorf("expected allowed=%t, got %t",
					tt.expected, allowed)
			}

			count := limiter.userStates["user1"].timestamps.Len()

			if count != tt.expectedCount {
				t.Errorf("expected %d timestamps, got %d",
					tt.expectedCount, count)
			}
		})
	}
}
func TestSlidingWindowLogConcurrent(t *testing.T) {
	limiter, err := newSlidingWindowLogWithClock(
		10*time.Second,
		5,
		func() time.Time {
			return time.Unix(0, 0)
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	var accepted atomic.Int64

	for range 1000 {
		wg.Add(1)

		go func() {
			defer wg.Done()

			if limiter.Allow("user1") {
				accepted.Add(1)
			}
		}()
	}

	wg.Wait()

	if got := accepted.Load(); got != 5 {
		t.Errorf("expected 5 accepted requests, got %d", got)
	}

	if got := limiter.userStates["user1"].timestamps.Len(); got != 5 {
		t.Errorf("expected 5 timestamps, got %d", got)
	}
}
func TestSlidingWindowLogCleanup(t *testing.T) {
	currentTime := time.Unix(0, 0)

	limiter, err := newSlidingWindowLogWithClock(
		10*time.Second,
		5,
		func() time.Time {
			return currentTime
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	limiter.Allow("user1")
	limiter.Allow("user2")

	currentTime = currentTime.Add(5 * time.Second)

	limiter.Allow("user2")
	limiter.Allow("user3")

	currentTime = currentTime.Add(5 * time.Second)

	limiter.cleanup()

	if _, exists := limiter.userStates["user1"]; exists {
		t.Error("user1 should have been deleted")
	}

	for _, userId := range []string{"user2", "user3"} {
		state, exists := limiter.userStates[userId]

		if !exists {
			t.Errorf("%s should not have been deleted", userId)
			continue
		}

		if state.timestamps.Len() != 1 {
			t.Errorf("%s should have exactly one timestamp", userId)
		}
	}

	if len(limiter.userStates) != 2 {
		t.Errorf("expected 2 users, got %d",
			len(limiter.userStates))
	}
}
func TestSlidingWindowLogShutdown(t *testing.T) {
	limiter, err := NewSlidingWindowLog(
		10*time.Second,
		5,
	)

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(limiter.Close)

	limiter.Close()
	limiter.Close()
}
