package ratelimiter

import (
	"testing"
	"time"
)

func BenchmarkTokenBucketRejected(b *testing.B) {
	bucket, err := newTokenBucketWithClock(
		1, 2, time.Minute,
		func() time.Time {
			return time.Unix(0, 0)
		},
	)

	if err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		bucket.Allow("user1")
	}
}

func BenchmarkTokenBucketAccepted(b *testing.B) {
	bucket, err := newTokenBucketWithClock(
		b.N, 2, time.Minute,
		func() time.Time {
			return time.Unix(0, 0)
		},
	)

	if err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		bucket.Allow("user1")
	}
}

func BenchmarkTokenBucketParallel(b *testing.B) {
	bucket, err := newTokenBucketWithClock(
		1, 2, time.Minute,
		func() time.Time {
			return time.Unix(0, 0)
		},
	)

	if err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()

	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			bucket.Allow("user1")
		}
	})
}
func BenchmarkTokenBucketRefill(b *testing.B) {
	currentTime := time.Unix(0, 0)

	bucket, err := newTokenBucketWithClock(
		5, 2, time.Minute,
		func() time.Time {
			return currentTime
		},
	)

	if err != nil {
		b.Fatal(err)
	}

	bucket.Allow("user1")

	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		currentTime = currentTime.Add(500 * time.Millisecond)

		bucket.Allow("user1")
	}
}
