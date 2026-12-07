package ratelimiter

import (
	"testing"
	"time"
)

func BenchmarkSlidingWindowLogRejected(b *testing.B) {
	limiter, err := newSlidingWindowLogWithClock(
		time.Minute, 1,
		func() time.Time {
			return time.Unix(0, 0)
		},
	)

	if err != nil {
		b.Fatal(err)
	}

	limiter.Allow("user1")

	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		limiter.Allow("user1")
	}
}

func BenchmarkSlidingWindowLogAccepted(b *testing.B) {
	currentTime := time.Unix(0, 0)
	capacity := b.N
	if capacity > 100000 {
		capacity = 100000
	}
	limiter, err := newSlidingWindowLogWithClock(
		time.Minute, capacity,
		func() time.Time {
			return currentTime
		},
	)

	if err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		if i > 0 && i%capacity == 0 {
			currentTime = currentTime.Add(time.Minute)
		}
		limiter.Allow("user1")
	}
}

func BenchmarkSlidingWindowLogParallel(b *testing.B) {
	limiter, err := newSlidingWindowLogWithClock(
		time.Minute, 1,
		func() time.Time {
			return time.Unix(0, 0)
		},
	)

	if err != nil {
		b.Fatal(err)
	}

	limiter.Allow("user1")

	b.ResetTimer()

	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			limiter.Allow("user1")
		}
	})
}
func BenchmarkSlidingWindowLogExpiration(b *testing.B) {
	currentTime := time.Unix(0, 0)

	limiter, err := newSlidingWindowLogWithClock(
		10*time.Second, 5,
		func() time.Time {
			return currentTime
		},
	)

	if err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		currentTime = currentTime.Add(2 * time.Second)

		limiter.Allow("user1")
	}
}
