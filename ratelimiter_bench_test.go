package ratelimiter

import (
	"testing"
	"time"
)

func BenchmarkFixedWindowParallel(b *testing.B) {
	r, err := newWithClock(time.Minute, 1, func() time.Time {
		return time.Unix(0, 0)
	})

	if err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()

	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			r.Allow("user1")
		}
	})
}
