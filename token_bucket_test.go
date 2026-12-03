package ratelimiter

import (
	"math"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestTokenBucket(t *testing.T) {
	startTime := time.Unix(0, 0)
	currentTime := startTime

	bucket, err := newTokenBucketWithClock(
		3, 2, time.Minute,
		func() time.Time {
			return currentTime
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name           string
		elapsed        time.Duration
		expected       bool
		expectedTokens float64
	}{
		{"first request", 0, true, 2},
		{"second request", 0, true, 1},
		{"third request", 0, true, 0},
		{"exhausted", 0, false, 0},
		{"partial refill", 250 * time.Millisecond, false, 0.5},
		{"full token refill", 500 * time.Millisecond, true, 0},
		{"no duplicate refill", 500 * time.Millisecond, false, 0},
		{"next refill", time.Second, true, 0},
		{"capacity limit", 10 * time.Second, true, 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			currentTime = startTime.Add(tt.elapsed)

			allowed := bucket.Allow("user1")

			if allowed != tt.expected {
				t.Errorf(
					"expected allowed=%t, got %t",
					tt.expected,
					allowed,
				)
			}

			actualTokens := bucket.userStates["user1"].availableToken

			if math.IsNaN(actualTokens) ||
				math.Abs(actualTokens-tt.expectedTokens) > 1e-9 {
				t.Errorf(
					"expected tokens=%f, got %f",
					tt.expectedTokens,
					actualTokens,
				)
			}
		})
	}
}
func TestTokenBucketConcurrent(t *testing.T) {
	bucket, err := newTokenBucketWithClock(
		5,
		2,
		time.Minute,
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

			if bucket.Allow("user1") {
				accepted.Add(1)
			}
		}()
	}

	wg.Wait()

	if got := accepted.Load(); got != 5 {
		t.Errorf("expected 5 accepted requests, got %d", got)
	}
}
func TestTokenBucketCleanup(t *testing.T) {
	currentTime := time.Unix(0, 0)

	bucket, err := newTokenBucketWithClock(
		5,
		2,
		time.Minute,
		func() time.Time {
			return currentTime
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	// user1: 3 remaining tokens
	bucket.Allow("user1")
	bucket.Allow("user1")

	// user2: 0 remaining tokens
	for range 5 {
		bucket.Allow("user2")
	}

	// user3: 4 remaining tokens
	bucket.Allow("user3")

	currentTime = currentTime.Add(time.Second)

	bucket.cleanup()

	if _, exists := bucket.userStates["user1"]; exists {
		t.Error("user1 should have been deleted")
	}

	if _, exists := bucket.userStates["user3"]; exists {
		t.Error("user3 should have been deleted")
	}

	state, exists := bucket.userStates["user2"]

	if !exists {
		t.Fatal("user2 should not have been deleted")
	}

	if math.Abs(state.availableToken-2) > 1e-9 {
		t.Errorf("expected 2 tokens, got %f", state.availableToken)
	}

	if len(bucket.userStates) != 1 {
		t.Errorf("expected 1 user, got %d", len(bucket.userStates))
	}
}
func TestTokenBucketShutdown(t *testing.T) {
	bucket, err := NewTokenBucket(5, 2, time.Minute)

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(bucket.Close)

	bucket.Close()
	bucket.Close()
}
